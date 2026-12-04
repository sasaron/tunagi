# コンテナの中から Docker Engine API で別のコンテナを起こす仕組みの検討と試作

確認日: 2026-12-04。この文書は検討と試作の記録で、design.md はまだ変えていない。

一次資料と、確かめた版:

- LocalStack 4.4.0: `pip download --no-deps localstack-core==4.4.0` で取った wheel のソース。image `localstack/localstack:4.4.0` の venv に入っている docker SDK は docker-py 7.1.0（image の中で `site-packages` を見て確認）。docker-py 7.1.0 のソースは `pip download docker==7.1.0` で取った
- apple/container 1.7.1: このマシンの CLI（`container --version` が 1.7.1）の help と実測。issue #2535、#2402（どちらも open）
- socktainer v1.6.1（最新のリリース、2026-11-09、コミット 71f2415e）のソース。実行はしていない
- hakomichi: main の 617e3d974。`docker-compose.yaml`、`docker/localstack/lambda.sh`、`magefiles/lambda.go`

## 1. 背景と課題

hakomichi の開発環境を Docker なしで tunagi に載せるとき、残る障害は LocalStack 4.4.0 の Lambda だけである。LocalStack は `/var/run/docker.sock` をマウントし、関数ごとのコンテナを Docker Engine API で起こす。tunagi がこの API の必要な分を被せれば、hakomichi の compose ファイルを変えずに済む。

design.md は Docker Engine API を対象外とし（第 2 節）、socktainer の上に作る案を採らなかった（第 6 節）。この判断を覆すかが論点である。

hakomichi の起こし方は 3 通りある。`lambda.sh` は 3 関数を登録する（register-cognito-user、create-print-queue、document）。`magefiles/lambda.go` は print-agent を含む 4 関数を作るが、print-agent は登録されない（617e3d974 で確認）。

| 起こし方 | 関数 | 関数から引く名前 |
| --- | --- | --- |
| 同期の Invoke | register-cognito-user | `cognito` |
| SNS の購読（hakomichi-event） | create-print-queue | LocalStack（SDK の既定の宛先） |
| SQS のイベントソースマッピング（hakomichi-document） | document（同期でも呼ばれる） | `localstack` |

## 2. 目的とスコープ

目的は、tunagi が Docker API をどこまで被せれば LocalStack の Lambda が動くかを確かめ、作り方を選ぶことである。

やること:

- LocalStack 4.4.0 の Lambda が呼ぶ API を、ソースと実測の両方で洗い出す
- 各呼び出しを Apple container 1.7.1 で再現できるかを確かめる
- API を VM の中の LocalStack に届ける経路と、他のプロジェクトに触らせない境界を決める
- 作り方の案（A、B、C）を比べ、推す案で hakomichi を動かしてみる

やらないこと:

- 本体の実装、design.md の書き換え
- LocalStack 以外の Docker API の利用者（testcontainers、buildx など）への対応

## 3. 前提と制約

Apple container の制約のうち、今回効くもの（design.md 第 1 節より）:

- 1 コンテナ 1 VM。ソケットを含め、ホストとコンテナの間は VM 境界を越える
- 起動中のコンテナにネットワークを付け外しできない。マウントも作成時に決まる
- 停止したコンテナの終了コードが残らない（#2402）
- `container cp` はマウント先に書くと成功を返して消える（#2535）

LocalStack が Docker client を選ぶ条件（`utils/docker_utils.py` の `create_docker_client()`）: `LEGACY_DOCKER_CLIENT` が偽で、docker SDK が入っていて、`config.is_in_docker` が真なら `SdkDockerClient`。`is_in_docker` は `/usr/lib/localstack/.community-version` などの印のファイルで真になる（`config.py` の `in_docker()`）。image に `/usr/lib/localstack/.community-version` があり（`/.dockerenv` はない）、実測でも `Using SdkDockerClient` がログに出た。`SdkDockerClient` は `docker.from_env()` で client を作り、docker-py は `DOCKER_HOST` を読む（`utils/utils.py` の `kwargs_from_env`）。TCP も受ける。image の venv の python で `DOCKER_HOST=tcp://192.0.2.1:2375` として `docker.from_env(version="1.44").api.base_url` を見ると `http://192.0.2.1:2375` だった。

## 4. LocalStack 4.4.0 が呼ぶ Docker Engine API

実行器 `services/lambda_/invocation/docker_runtime_executor.py` の `start()` は、create、`copy_into_container`（init のバイナリ一式を `/` へ、関数のコードを `/var/task` へ）、追加のネットワークへの connect、start、IP の取得、9001 番に届くのを待つ、の順で進む。`stop()` は stop（timeout 5）と remove。`prepare_version()` は関数の作成時に image を pull する。

`SdkDockerClient` のメソッドから docker-py 7.1.0 の HTTP 呼び出しまで辿った結果と、試作の API で記録した実測を合わせたのが次の表である。実測の回数は、2 回目の試行（第 9 節）で hakomichi の 3 関数を 1 回ずつ起こし、そのうち 1 つが keepalive の満了で止められるまでの合計（ログは `study/dockerapi/testdata/hakomichi-trial.log`）。docker-py のコンテナの操作は、どれも先に `GET /containers/{name}/json` で名前から ID を引く（`containers.get`）。表の「名前で inspect」はその呼び出しである。

| いつ | LocalStack のメソッド | HTTP | 使う項目 | 実測回数 |
| --- | --- | --- | --- | --- |
| client の作成 | `docker.from_env()`（version が auto） | `GET /version`（版の接頭辞なし） | `ApiVersion` | 1 |
| 起動時 | `get_system_info()`（analytics） | `GET /info` | 何でもよい | 3 |
| Lambda の検証 | `has_docker()`（lru_cache） | `GET /_ping` | 200 | 1 |
| 関数の作成 | `pull_image()` | `POST /images/create?fromImage=&tag=&platform=` の後に `GET /images/{name}/json` | 進行の JSON、`Id` | 1 と 1 |
| 自分の IP | `get_container_ipv4_for_network()`（LocalStack 自身） | `GET /containers/{name}/json`、`GET /networks/{net}` | `Id`、`Containers[Id].IPv4Address`（CIDR 表記） | 1 と 1 |
| 起動 | `create_container()` | `POST /containers/create?name=&platform=` の後に `GET /containers/{id}/json` | 下の本文 | 3 と 3 |
| 起動 | `copy_into_container()`（init と関数のコードで 2 回） | 名前で inspect、`HEAD /containers/{id}/archive?path=`（版の接頭辞なし）、`PUT /containers/{id}/archive?path=` | `X-Docker-Container-Path-Stat` の mode のディレクトリのビット | 6、6、6 |
| 起動 | `connect_container_to_network()` | `GET /networks/{net}`、`POST /networks/{net}/connect` | ネットワークが 2 つ以上のときだけ | 0 |
| 起動 | `start_container()` | 名前で inspect、`POST /containers/{id}/start` | 204 | 3 と 3 |
| 起動 | `get_container_ipv4_for_network()`（関数） | 名前で inspect、`GET /networks/{net}` | 自分の IP と同じ | 3 と 3 |
| 停止 | `stop_container()`、`remove_container()` | 名前で inspect、`POST /containers/{id}/stop?t=5`、名前で inspect、`DELETE /containers/{id}?force=True` | 204 | 各 1 |
| 起動に失敗したとき | `get_container_logs()` | 名前で inspect（`Config.Tty`）、`GET /containers/{id}/logs` | Tty が偽なら 8 バイトの見出しの多重化形式 | 0（docker CLI で確認） |

名前で inspect は合計 14 回（関数ごとに copy の 2 回、start、IP で 4 回、停止で 2 回）。

create の本文で LocalStack が渡す項目は、`Image`、`Entrypoint`（`["/var/rapid/init"]`）、`Env`、`HostConfig.NetworkMode`（`LAMBDA_DOCKER_NETWORK` の先頭）、`HostConfig.Dns`（下記）、`NetworkingConfig` で、ポート、マウント、ラベル、`DnsSearch` は渡さない（`LAMBDA_DEV_PORT_EXPOSE`、hot reload、`LAMBDA_DOCKER_FLAGS` を使わない場合）。

`HostConfig.Dns` には LocalStack 自身の IP が入る。LocalStack の DNS サーバが動いていると（4.4.0 の既定）、関数のコンテナの DNS を LocalStack に向けるためである（`docker_runtime_executor.py` の `start()`）。LocalStack の DNS は、知らない名前を上流に送る。上流は、元の resolv.conf の nameserver のうち検証用のドメインを引けた最初のもので、どれも引けなければ 8.8.8.8 を試す（`dns/server.py` の `get_available_dns_server`）。Apple container では gateway が選ばれるはずだが、LocalStack のログで確かめてはいない。関数から `cognito` が引けたことだけを確かめた。

LocalStack は自分のコンテナ名を `HOSTNAME` から引く（`utils/container_networking.py` の `get_main_container_name`）。Apple container 1.7.1 は環境変数 `HOSTNAME` を設定しない（`sh -c 'echo $HOSTNAME'` が空だった）ので、`MAIN_CONTAINER_NAME`（既定 `localstack-main`）が使われる。試作では helper file で `MAIN_CONTAINER_NAME` を tunagi のコンテナ名にした。`HOSTNAME_FROM_LAMBDA` を渡せば自分の IP の inspect は省けるが、関数のコンテナ名の接頭辞には `MAIN_CONTAINER_NAME` が使われ続ける。

関数のコンテナ名は `<main>-lambda-<関数名>-<32 桁の 16 進>` で、hakomichi では `hakomichi-localstack-1-lambda-hakomichi-register-cognito-user-f570ada3bb74d58d1ba63a2b3c652485` の 94 文字になる。Apple container の ID の上限 63 文字を超えるので、名前の対応表が要る。

hakomichi の `SERVICES` で動く範囲では、他に Docker API を呼ぶ所はない。wheel の中で `DOCKER_CLIENT.` と `CONTAINER_CLIENT.` を呼ぶのは、Lambda の実行器とネットワークの補助のほか、`runtime/main.py`（起動時の情報表示、自分の inspect）、`utils/analytics/metadata.py`（info）、`utils/bootstrap.py` と `utils/diagnose.py`（CLI と診断）、`lambda_service.py` の image 形式の関数（Pro の機能）だけだった。実測でも 501 を返した呼び出しは 0 件だった。

## 5. Apple container 1.7.1 での再現

| API | 再現 | 手段 |
| --- | --- | --- |
| version、info、_ping | できる | 固定の応答 |
| images/create、images/{name}/json | できる | `container image pull --platform`、`container image inspect` |
| containers/create | できる（遅らせる） | 記録だけして ID を返す。`container create` は start まで遅らせる |
| archive の HEAD と PUT（起動前） | 条件つきでできる | 下記 |
| networks/connect（起動前） | できる | 記録して start の `--network` に足す |
| networks/connect（起動後） | できない | 409 を返す。LocalStack は起動前にしか呼ばない |
| start | できる | `container run -d`。名前は `<project>-dk-<hash>` に置き換える |
| containers/{id}/json、networks/{net} | できる | `container list --all --format json` から組み立てる |
| stop、DELETE | できる | `container stop --time`、`container delete --force` |
| logs | 近似 | `container logs`。stdout と stderr を分けられないので、すべて stdout の枠で返す |

起動前のファイルの流し込み。`container cp` は起動前のコンテナに使えない。実測では `container create` の直後の `container cp` が `container ... is not running` で終了コード 1 になった。また作成後にマウントを足す手段もない。そこで試作は、create を記録だけにし、PUT された tar を 1 つずつ Mac 側のステージングのディレクトリに展開し、start のときに bind mount で渡す。どこをマウントするかは、tar ごとに、展開した木を `/` から下り、子がディレクトリ 1 つだけの間は下り、ファイルを持つ最初のディレクトリを丸ごとマウントする。`/` の直下のファイルは 1 つずつマウントする。2 回目の試行のログでは、どの関数も `-v <ステージング>:/var/rapid` と `-v <ステージング>:/var/task` の 2 つになった。

1 回目の試行では 2 つの tar を同じ木に展開していたので、共通の親の `/var` を丸ごとマウントしていた。image の `/var/runtime/bootstrap` なども隠れたが、provided.al2023 では LocalStack の init が `/var/task/bootstrap` を起こすので関数は動いた。気づいて直し、2 回目の試行をした。

この方法は Docker と意味が違う。Docker の put_archive は image のファイルシステムに重ねて書くが、マウントは image がそのパスに持つ内容を隠す。`public.ecr.aws/lambda/provided:al2023` では `/var/rapid` と `/var/task` は空のディレクトリだった（`ls -A` で確認）ので、LocalStack と provided.al2023 の組み合わせでは何も隠れない。他のランタイムの image は確かめていない。HEAD archive には、image を見られないので、どのパスにも「ディレクトリがある」と答える。LocalStack はそれを受けて `.` を根とする tar を送ってくる。

`LAMBDA_PREBUILD_IMAGES=1` にすると、LocalStack は copy_into_container を使わず、関数の作成時に init とコードを `COPY` する Dockerfile で image を作る（`prepare_image()` が `build_image` を呼ぶ）。その場合の API は `POST /build`（tar の build context）になり、`container build` で再現できる見込みがある。マウントで隠す問題は消えるが、関数を作るたびに build が走る。試していない。

実測で確かめたこと:

- ファイル単位の bind mount は、image にない親ディレクトリ（`/var/rapid`）でも作られ、実行ビットも残る
- ディレクトリの bind mount も同じく動く

ネットワークと名前解決。LocalStack が create で指定する `hakomichi_default` は、tunagi が作る Apple container のネットワーク名と同じなので、そのまま `--network` に渡せる。名前解決のために、試作は `--dns-search <net>.<project>.<parent>`（tunagi の `dns.NetworkDomain`）を足す。`HostConfig.Dns` も `--dns` で渡す。関数のコンテナの中の resolv.conf は `nameserver <LocalStack の IP>` と `search default.hakomichi.tunagi.internal` になり、`cognito` と `localstack` が引けた。関数からは moto に届いた（lookup が sub を返した）。

関数には alias を付けていない。LocalStack は関数を IP で呼ぶので要らない。起動後のネットワークの付け外しの制約は、LocalStack が connect を start より前に呼ぶので効かない。

LocalStack から関数のコンテナの IP の 9001 番へ。同じ Apple container のネットワークにいるので届いた。関数から LocalStack へは `LOCALSTACK_RUNTIME_ENDPOINT`（`http://<LocalStack の IP>:4566/...`）で届いた。

その他の設定の扱い:

- `LAMBDA_KEEPALIVE_MS`（既定 600000）: 最後の呼び出しから 10 分で LocalStack が stop と DELETE を呼ぶ。2 回目の試行で、SNS で起きた関数が 10 分後に消されたのを確かめた。LocalStack を先に消すと、これが呼ばれずに関数のコンテナが残る（第 9 節）
- `LAMBDA_RUNTIME_ENVIRONMENT_TIMEOUT`（既定 20 秒）: start から 9001 番に届くまでの待ち時間。試行の `container run -d` は 1.2 から 2.8 秒で、足りた
- `LAMBDA_DEV_PORT_EXPOSE`: 関数の 9001 番をホストに公開し、`127.0.0.1` で呼ぶ。LocalStack がホストで動く場合のためのもので、今回は使わない。試作はポートの公開を断る
- `LEGACY_DOCKER_CLIENT`: 真にすると docker CLI を呼ぶ `CmdDockerClient` になる。4.4.0 の image には docker CLI がない（`which docker` が見つけない）ので、この設定は使えない

## 6. API の届け方

| 案 | 実測 | 境界 | 欠点 |
| --- | --- | --- | --- |
| Mac で TCP を待ち受け、`DOCKER_HOST=tcp://<gateway>:<port>` | 未確認（下記） | 待ち受けのアドレスとトークン | macOS のファイアウォールが受信を尋ねる。0.0.0.0 で待つと LAN に Docker API を晒す。gateway のアドレスを持つホスト側のインターフェースを見つけられなかった |
| unix socket を bind mount | 動かない | ファイルの権限 | virtiofs はソケットを通さない。中から connect すると失敗した |
| `container run --ssh` でソケットを転送 | 動く | ソケット 1 つをプロジェクトに 1 つ | SSH エージェントの転送を乗っ取る。転送先は `/var/host-services/ssh-auth.sock` に固定 |

TCP は確かめきれなかった。Mac で python の HTTP サーバを 0.0.0.0:23750 で待ち、コンテナから gateway の 192.168.65.1 と bridge100 の 192.168.64.1 に向けて取りに行ったところ、どちらも時間切れになった。そのとき macOS のダイアログが出ていて（ファイアウォールの受信の確認とみられるが内容は不明）、答えていない。ファイアウォールは有効（`socketfilterfw --getglobalstate`）。届かないという結論にはしない。

`--ssh` は、`container` を起こすプロセスの `SSH_AUTH_SOCK` が指すソケットを、コンテナの `/var/host-services/ssh-auth.sock` に転送し、同じ名前の環境変数を設定する。中身は検査されないので、Docker API のソケットを指させれば HTTP が通る。試作では tunagi を `SSH_AUTH_SOCK=<API のソケット> tunagi up` で起こし、`x-tunagi.docker_api: true` のサービスにだけ `--ssh` を付け、helper file で `DOCKER_HOST=unix:///var/host-services/ssh-auth.sock` を渡した。関数は 1 つずつ起こしたので、同時に多くの接続が来たときの振る舞いは確かめていない。

試作の境界:

- ソケットは 0600 で、プロジェクトごとに 1 つ
- create はプロジェクトのネットワーク（`<project>_` で始まる名前）にしか入れない。`bridge` と `default`、bind mount、ポートの公開は断る
- inspect とネットワークの inspect に見せるのは、プロジェクトの compose のコンテナ（`com.docker.compose.project` のラベル）と、この API が作ったコンテナ（`dev.tunagi.docker-api.project` のラベル）だけ。前者は読むだけで、start、stop、DELETE はこの API が作ったコンテナにしか効かない。一覧（`GET /containers/json`）はこの API が作ったコンテナしか返さない
- image の pull はマシン全体に効く（Apple container の image はプロジェクトに閉じない）

## 7. 作り方の比較

| | A: tunagi が必要な分の API を持つ | B: socktainer を起こし、ネットワークと名前解決を補う | C: socktainer に寄稿する |
| --- | --- | --- | --- |
| 実装の量 | 試作で Go 787 行と tunagi 側 12 行。本体にすると状態の永続化、down との連携、試験が増える | socktainer の起動と停止、プロジェクトの境界の proxy、search domain の注入。境界の proxy は A とほぼ同じ量になる | 起動前のディレクトリの流し込みを入れる変更。量は未見積もり |
| LocalStack が動くか | 動いた（第 9 節） | 既定の設定では動かないと読める（未実行）。下記 | 受け入れられれば B と同じ問題が残る |
| 壊れやすさ | LocalStack と docker-py の呼び方に合わせて作るので、版が上がると足りない API が出うる。未知の呼び出しは 501 で分かる | socktainer の版とネットワークの作り（DNS の sidecar、環境変数の DSN の書き換え）に依る | 上流の判断に依る |
| design.md 第 2 節に収まるか | 収まらない。対象外の書き換えが要る。ただし「compose のサービスが同じプロジェクトの中に別のコンテナを起こす分だけ」に絞れる | 収まらない。Docker API を tunagi の外に置くが、tunagi の名前解決と食い違う | B と同じ |

B が LocalStack で動かないと読んだ理由。socktainer v1.6.1 は、起動前のコンテナへの PUT archive を `stagePreStartInjection` で受けるが、tar にディレクトリの項目があると `cannot copy a directory into ... before it starts` で断る（`Sources/socktainer/Clients/ClientArchiveService.swift`）。ディレクトリのマウントは image の内容を隠すから、というのがコメントにある理由である。LocalStack は `Util.tar_path` で `<dir>/.` を丸ごと tar にするので、init の一式（`./var`、`./var/rapid` を含む）の PUT で断られるはずである。socktainer は実行していないので、ここは読んだだけの結論である。

`LAMBDA_PREBUILD_IMAGES=1` なら流し込みを使わないので、この障害は避けられるかもしれない。socktainer に `BuildRoute.swift` はあるが、LocalStack の build の呼び方で通るかは確かめていない。

B のネットワーク。socktainer の create は `HostConfig.DnsSearch` を受けるが、LocalStack は送らないので、`cognito` のような短い名前を tunagi の search domain で引けない。socktainer には独自の DNS の sidecar と、環境変数の DSN を IP に書き換える処理がある（`ContainerCreateRoute.swift` のコメント）。tunagi の alias と search domain と組み合わせたときの動きは確かめていない。socktainer にプロジェクトで絞る仕組みがあるかは、create の経路を読んだ範囲では見当たらなかった（全体は読んでいない）。プロジェクトに閉じるなら、前に proxy を置くことになる。ソケットを VM の中に届ける問題（第 6 節）も A と同じく残る。

C の見込み。socktainer はディレクトリを意図して断っているので、同じ手（マウント）では受け入れられにくい。image の内容を残すには、初回の起動前に rootfs を作って書き込む別の仕組みが要る。上流が受けるかは不明。

## 8. 推す案と理由

A を推す。理由は 3 つある。

1. 試作で hakomichi の 3 通りの起こし方がすべて通った
2. tunagi の名前解決（search domain）とプロジェクトの境界を、API の側で直接当てられる。B では LocalStack が search domain を送らないので外から補う必要があり、プロジェクトの境界にも proxy が要る。その量は A と大きく変わらない
3. 既定の設定（`LAMBDA_PREBUILD_IMAGES` なし）では、B と C は起動前のディレクトリの流し込みで止まると読める。直すには socktainer の設計判断を覆す必要がある。`LAMBDA_PREBUILD_IMAGES=1` で避けられる可能性はあり、B を捨てる理由は 1 と 2 のほうが強い

A は design.md の「Docker Engine API は対象外」を覆す。範囲は「compose のサービスが同じプロジェクトの中に別のコンテナを起こすための、プロジェクトに閉じた最小の API」に絞り、汎用の Docker 互換は引き続き対象外にする、という書き方を提案する。

## 9. 試作の結果

ブランチ `docker-api-study` に置いた。本体には広げていない。

- `study/dockerapi/main.go`: API。`-socket`、`-project`、`-data`（ステージング）を取る。すべての要求をログに残し、知らない経路は 501 を返す
- `internal/compose/convert.go`: `x-tunagi.docker_api: true` のサービスに `--ssh` を足す（12 行）
- `study/dockerapi/testdata/hakomichi-compose.tunagi.yaml`: hakomichi に置いた helper file（hakomichi にはコミットしていない）
- `study/dockerapi/testdata/hakomichi-trial.log`: 2 回目の試行の API 側のログ。create の本文と、`container run` の `-e` の値は除いた（関数の環境変数と、LocalStack が渡す一時の認証情報を含むため）

hakomichi の helper file:

```yaml
services:
  localstack:
    x-tunagi:
      docker_api: true
    environment:
      DEBUG: "1"
      DOCKER_HOST: unix:///var/host-services/ssh-auth.sock
      MAIN_CONTAINER_NAME: ${COMPOSE_PROJECT_NAME:-hakomichi}-localstack-1
    volumes: !override
      - localstack:/var/lib/localstack
      - ./docker/localstack/init:/etc/localstack/init/ready.d:ro
```

手順は、API を `-project hakomichi` で起こし、`SSH_AUTH_SOCK=<API のソケット> tunagi up -d localstack cognito-init lambda-init` を流した。hakomichi は 617e3d974 を手元の別の clone に置いて使った。`awslocal` は Mac にないので、LocalStack の image を `hakomichi_default` に入れて実行した。試行は 2 回した。1 回目は第 5 節のマウントの誤りがあり、直して 2 回目をした。結果は両方で同じで、数字は断りがなければ 2 回目のもの。

通ったこと:

| 試したこと | 結果 |
| --- | --- |
| lambda-init による 3 関数の登録（image の pull を含む） | 3 関数とイベントソースマッピング（Enabled）ができた |
| `awslocal lambda invoke --function-name hakomichi-register-cognito-user`（`{"action":"lookup","email":"dev@hakomichi.example"}`） | StatusCode 200、sub が返った。冷えた状態からの往復が 2.06 秒（1 回目は 2.16 秒） |
| SNS: hakomichi の `TestTopicSubscription`（`go test -tags integration`、Mac から localhost:4566） | PASS。create-print-queue が起き、試験が待つ印刷キューができた |
| SQS: hakomichi-document のキューに 1 通送る | document が起き、そのメッセージ ID を受けた。中身が試験用の JSON なので関数は「レコードを読めない」で失敗した。起こし方の確認としては足りる |
| stop と remove | 1 回目は関数の削除で、2 回目は keepalive の満了で、stop?t=5 と DELETE が通り、コンテナが消えた |

所要時間の実測: image の pull 8.7 秒（1 回目、初回の 1 回だけ）、`container run -d` 1.2 から 2.8 秒（2 回の試行の 7 回）、PUT archive 0.1 から 0.4 秒。

止まったことと見つかったこと:

1. `tunagi down` がネットワークの削除で失敗した。LocalStack を先に消すので、keepalive の満了前の関数のコンテナが残り、`hakomichi_default` を参照していた。本体では、down がこの API の作ったコンテナ（ラベルで分かる）も消す必要がある
2. API の状態はメモリにだけある。API を止めると、動いている関数のコンテナとの対応が失われる。本体では状態をラベルとステージングのディレクトリから復元する必要がある
3. 無関係だが、`tunagi down -v` が共有ボリュームの Go のモジュールキャッシュ（`hakomichi_gomod`）を消せなかった。Go はキャッシュのファイルを書き込み不可にするので、`unlinkat ... permission denied` になる。別に直す
4. lambda-init の成否は分からなかった。`lambda.sh` は出力を捨て、Apple container は終了コードを残さない（#2402）。`-d` で起こしたので tunagi も待っていない。関数ができていたことで成功とみなした

## 10. リスクと未決事項

リスク:

- `--ssh` の転送先が `/var/host-services/ssh-auth.sock` であることは、ドキュメントに書かれた約束ではなく 1.7.1 での実測である。版が変わると変わりうる
- 起動前の流し込みをマウントで代えるので、image が同じパスに持つ内容を隠す。LocalStack 以外の利用者では壊れうる
- LocalStack や docker-py の版が上がると、呼ぶ API が増えうる。501 のログで気づける
- LocalStack が関数に渡す `Dns` は LocalStack の IP で、関数の名前解決は LocalStack の DNS の転送に依る。上流を決めるのに検証用のドメインを外に引きに行くので、ネットワークのない環境では転送が切れうる（`get_available_dns_server`、未確認）。LocalStack の DNS を止めた構成（`DNS_ADDRESS=0`）も試していない

実装に進むときに決めること:

1. design.md 第 2 節の「Docker Engine API は対象外」を、プロジェクトに閉じた最小の API に限って対象にするか
2. 届け方を `--ssh` の転送にするか、TCP にするか。TCP なら、待ち受けるアドレス、ファイアウォールの確認、トークンの扱いを決める。TCP は今回確かめきれていないので、先に確かめる
3. 有効にする書き方。`x-tunagi.docker_api` のような明示か、`/var/run/docker.sock` のマウントの検出か。検出にすると hakomichi の helper file から `volumes: !override` と `DOCKER_HOST` を除ける
4. `MAIN_CONTAINER_NAME` を helper file で渡すか、tunagi がコンテナに `HOSTNAME` を設定するか
5. API のプロセスの寿命。`up` の間だけか、launchd で常駐させるか。`up -d` の後も LocalStack は関数を起こすので、`up` の間だけでは足りない
6. down と prune が、この API の作ったコンテナとステージングを消すこと
7. 起動前の流し込みのやり方。マウントの経験則のままか、image の中を見てから決めるか、`LAMBDA_PREBUILD_IMAGES=1` を勧めて `POST /build` を実装するか
8. logs の stdout と stderr を分けられない点を受け入れるか

## 11. 検証方法

本体に進むなら、次が確かめられれば完了とする。

- hakomichi の `tunagi up` で `lambda-init` が通り、同期の Invoke、SNS、SQS の 3 通りが動く（今回の試作と同じ）
- `tunagi down` がこの API の作ったコンテナを消し、ネットワークの削除が通る
- API を止めて起こし直しても、動いている関数のコンテナを stop と DELETE できる
- 別のプロジェクトのソケットから、このプロジェクトのコンテナとネットワークが見えない（404）
- 単体の試験: create の本文から `container run` の引数への変換、ステージングからマウントへの変換、多重化の logs の枠
