# スマートメーター電流監視

RS-WSUHA-P を使い、Wi-SUN Bルートで瞬時電力（ECHONET Lite E7）を10秒ごとに取得します。買電側の瞬時電力を設定電圧で割った電流の目安がしきい値を超えると、Discord に通知します。Go でビルドした単一バイナリで動作します。

## Homebrew でインストールする（macOS・Linux）

RS-WSUHA-P、送配電会社から発行された Bルート認証 ID とパスワード、Discord のチャンネル設定で発行した Webhook URL が必要です。[ラトックシステムのスタートガイド](https://www.ratocsystems.com/dlmanual/wisun/wsuha_startguide/)

```sh
brew install legnoh/etc/smart-meter-monitor
smart-meter-monitor init
```

`$(brew --prefix)/etc/smart-meter-monitor/config.toml` に Bルート認証情報と Discord Webhook URL を入力します。設定項目は[設定ファイル](#設定ファイル)を参照してください。

手動で監視を実行している場合は終了してから、サービスを起動します。Linux でシリアルポートを開けない場合は、[権限エラーの対処](#linux-で-devttyusb0-が-permission-denied-になる場合)を参照してください。

```sh
smart-meter-monitor start --check-config
brew services start legnoh/etc/smart-meter-monitor
brew services info legnoh/etc/smart-meter-monitor
tail -F "$(brew --prefix)/var/log/smart-meter-monitor.log"
```

通常の `brew services start` はログイン時に起動するよう登録します。Linux では systemd のユーザーサービスが利用できる環境が必要です。設定変更後は `brew services restart legnoh/etc/smart-meter-monitor`、停止は `brew services stop legnoh/etc/smart-meter-monitor` を使います。[Homebrew のサービス仕様](https://docs.brew.sh/Manpage#services-subcommand)

### ログのローテーション

Homebrew サービスのアプリログは `$(brew --prefix)/var/log/smart-meter-monitor.log` に出力します。Timberjack がファイルのサイズを基準に約 10 MiB で切り替え、バックアップを最大3世代 gzip 圧縮で保持します。起動エラーなどの標準出力・標準エラーは同じディレクトリの `smart-meter-monitor-service.log` に記録されます。

手動起動でも、既存のディレクトリを指定して `smart-meter-monitor start --log-file /path/to/smart-meter-monitor.log` を実行すると自動ローテーションを使えます。同じログファイルを複数のプロセスから同時に使用しないでください。

## 設定ファイル

`init` が表示した設定ファイルに認証情報と Webhook URL を入力します。作成時のファイル権限は 600 で、再度 `init` を実行しても既存の設定を上書きしません。アプリはモジュールの UART や ERXUDP 出力形式の保存設定を書き換えません。

| 設定 | 内容 |
| --- | --- |
| `port` | `"auto"` で USB アダプターを自動検出します。ポートを固定する場合は macOS の `/dev/cu.usbserial-XXXX`、Linux の `/dev/ttyUSB0` などを指定します。 |
| `usb_serial` | 自動検出で USB シリアル番号を指定します。同じ USB ID の機器が複数ある場合に使います。 |
| `route_id` / `route_password` | Bルート認証 ID とパスワード |
| `discord_webhook` | Discord の Webhook URL |
| `threshold_amps` | 通知する電流のしきい値（A）。例は 25 A |
| `voltage` | 電流換算に使う電圧（V）。100 V 換算なら 100 |
| `rtscts` | Go 版はモジュール側の RTS/CTS を無効にして `false` を指定 |
| `hex_payload` | ERXUDP を 16 進テキストで出力する設定なら `true`。バイナリ出力なら `false` |

macOS と Linux では、`port = "auto"` で RS-WSUHA-P の USB ID `0403:6015` に一致するポートを探し、Bルート認証の前に `SKVER` への応答を確認します。USB を挿し直した場合は、次の再接続時にポートを探し直します。既存の設定で使う場合は `port` を `"auto"` に変更してください。

同じ USB ID の候補が複数ある場合は、`smart-meter-monitor ports --usb` に表示される USB シリアル番号を `usb_serial = "XXXXXXXX"` の形式で指定します。ポートを固定する場合は `port` にデバイスパスを指定できます。

Linux で `/dev/serial/by-id/` に対象のリンクがあれば、抜き差しに備えてそのパスを `port` に指定できます。

- しきい値を超えた最初の計測で通知します。しきい値以下に戻ると、次の超過で再度通知します。
- 通知の送信が失敗すると、次の計測でも超過していれば再試行します。メーターとの通信が途切れた場合は再接続します。
- 2600 W を 100 V で換算すると 26 A です。力率や各相の実測電流は反映されません。逆潮流時は買電側の電流を 0 A として扱います。[ラトックシステムのBルート通信資料](https://www.ratocsystems.com/sol/wp-content/uploads/2023/07/wsuha_broute.pdf)

## しきい値を超えたら Nature Remo で家電をオフにする

[Nature のポータル](https://home.nature.global/)でアクセストークンを発行し、Cloud API の `GET /1/appliances` で対象を確認します。エアコンには家電の `id`、個別に登録した OFF ボタンには `signals[].id` を使います。ON/OFF を切り替える共通ボタンを指定すると、すでにオフの場合にオンになるため、専用の OFF 信号を登録してください。[Nature Remo Cloud API](https://developer.nature.global/)

```sh
curl -fsS -H "Authorization: Bearer ${NATURE_REMO_TOKEN:?アクセストークンを設定してください}" https://api.nature.global/1/appliances |
  jq -r '.[] | .nickname as $name | (if .type == "AC" then [$name, "appliance_id", .id] else empty end), (.signals[]? | [$name, .name, .id]) | @tsv'
```

`config.toml` の末尾に設定します。操作対象の数だけ `[[nature_remo.targets]]` を追加し、各対象に `appliance_id` と `signal_id` のどちらか一方を指定します。`name` は Discord に表示される名前です。従来の `[nature_remo]` 直下の `appliance_id` は単体設定として引き続き使えます。複数台形式に移行するときは、その行を対象のテーブルへ移します。

```toml
[nature_remo]
token = "Nature Remo のアクセストークン"

[[nature_remo.targets]]
name = "リビングのエアコン"
appliance_id = "00000000-0000-0000-0000-000000000001"

[[nature_remo.targets]]
name = "寝室のエアコン"
appliance_id = "00000000-0000-0000-0000-000000000002"

[[nature_remo.targets]]
name = "リビングの照明"
signal_id = "00000000-0000-0000-0000-000000000003"
```

```sh
smart-meter-monitor start --check-config
brew services restart legnoh/etc/smart-meter-monitor
```

しきい値を超えると、通常の Discord 通知に加え、指定した家電へ電源オフ指示を送ります。Nature Remo API が指示を受け付けた家電の名前を Discord に通知します。赤外線が届いて停止したかは API から確認できません。超過中は失敗した家電だけを次回計測で再試行します。

## Linux で `/dev/ttyUSB0` が `Permission denied` になる場合

まず、デバイスの所有グループとログイン中のユーザーのグループを確認します。

```sh
ls -l /dev/ttyUSB0
id
getent group dialout
```

デバイスが `root:dialout` 所有で、`getent group dialout` に自分のユーザー名がなければ、グループに追加して SSH などのログインセッションを開き直します。

```sh
sudo usermod -aG dialout "$(id -un)"
```

`getent group dialout` に自分のユーザー名があるのに、`id` や監視プロセスの `Groups:` に `dialout` の GID がない場合は、実行中のプロセスにグループ変更が反映されていません。次のコマンドで、`dialout` を使うとポートを開けるか確認します。

```sh
sg dialout -c '(: <> /dev/ttyUSB0) && echo "ポートを開けました"'
```

開けた場合は、systemd のユーザーマネージャーを再起動してから監視サービスを再起動します。**同じユーザーの他のユーザーサービスも一時停止する**ため、影響のないタイミングで実行してください。

```sh
sudo systemctl restart "user@$(id -u).service"
brew services restart legnoh/etc/smart-meter-monitor

pid=$(systemctl --user show sh.brew.smart-meter-monitor.service -p MainPID --value)
awk '/^Groups:/' "/proc/$pid/status"
```

`Groups:` に `getent group dialout` が示した GID（今回の例では `20`）が含まれていれば、サービスにグループ変更が反映されています。デバイスの所有グループが異なる場合や `sg dialout` でも開けない場合は、デバイスの権限を確認してください。コンテナで動かしている場合はホスト側のデバイス割り当ても確認します。

## ソースからビルドする

```sh
CGO_ENABLED=0 go build -trimpath -o smart-meter-monitor .
./smart-meter-monitor init
```

表示された設定ファイルを編集してから実行します。

```sh
./smart-meter-monitor start --check-config
./smart-meter-monitor start
```

`start` はフォアグラウンドで監視を続けます。Homebrew 以外でインストールした場合、既定の設定先は macOS では `~/Library/Application Support/smart-meter-monitor/config.toml`、Linux では `${XDG_CONFIG_HOME:-$HOME/.config}/smart-meter-monitor/config.toml` です。別の設定先を使う場合は `init` と `start` の両方に `--config PATH` を指定します。作業ディレクトリの既存の設定は `start --config ./config.toml` で引き続き利用できます。

Linux 32ビット ARMv7 用の単一バイナリは [GitHub Releases](https://github.com/legnoh/smart-meter-monitor/releases) から取得できます。

## 開発とリリース

CLI の定義は `main.go` と `cmd/`、監視処理と設定ファイルのひな形は `internal/monitor/` にあります。`--debug` または `DEBUG=true` でデバッグログを有効にできます。

```sh
go test ./...
goreleaser release --snapshot --clean
```

`v*` タグを push すると CI が GitHub Release を作成します。CI の成果物 `smart-meter-monitor-formula` に含まれる Ruby ファイルを、公開済みのリリースを確認してから [legnoh/homebrew-etc](https://github.com/legnoh/homebrew-etc) の `Formula/smart-meter-monitor.rb` に反映します。

Linux 用 bottle は [homebrew-etc の Bottle smart-meter-monitor ワークフロー](https://github.com/legnoh/homebrew-etc/actions/workflows/bottle-smart-meter-monitor.yml) で x86_64 と ARM64 向けに作成します。formula を対象バージョンに更新してからワークフローを実行し、生成された bottle をアプリの同じバージョンの GitHub Release へアップロードします。生成されたチェックサムを formula の `bottle do` に反映すると、利用者はビルドツールなしでインストールできます。
