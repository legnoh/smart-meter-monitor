# スマートメーター電流監視

RS-WSUHA-P を使い、Wi-SUN Bルートで瞬時電力（ECHONET Lite E7）を10秒ごとに取得します。買電側の瞬時電力を設定電圧で割った電流の目安がしきい値を超えると、Discord に通知します。Go でビルドした単一バイナリで動作します。

## 準備

RS-WSUHA-P、送配電会社から発行された Bルート認証 ID とパスワード、Discord のチャンネル設定で発行した Webhook URL が必要です。macOS では、接続前後のシリアルポートを比べて対象を特定できます。[ラトックシステムのスタートガイド](https://www.ratocsystems.com/dlmanual/wisun/wsuha_startguide/)

```sh
CGO_ENABLED=0 go build -trimpath -o smart-meter-monitor .
./smart-meter-monitor --list-ports
(umask 077; cp -n config.example.toml config.toml)
```

| 設定 | 内容 |
| --- | --- |
| `port` | USB アダプターのシリアルポート。macOS は `/dev/cu.usbserial-XXXX`、Linux は `/dev/ttyUSB0` など |
| `route_id` / `route_password` | Bルート認証 ID とパスワード |
| `discord_webhook` | Discord の Webhook URL |
| `threshold_amps` | 通知する電流のしきい値（A）。例は 25 A |
| `voltage` | 電流換算に使う電圧（V）。100 V 換算なら 100 |
| `rtscts` | Go 版はモジュール側の RTS/CTS を無効にして `false` を指定 |
| `hex_payload` | ERXUDP を 16 進テキストで出力する設定なら `true`。バイナリ出力なら `false` |

認証情報と Webhook URL は権限を 600 にした設定ファイルへ保存してください。アプリはモジュールの UART や ERXUDP 出力形式の保存設定を書き換えません。

```sh
./smart-meter-monitor --check-config
./smart-meter-monitor
```

- しきい値を超えた最初の計測で通知します。しきい値以下に戻ると、次の超過で再度通知します。
- 通知の送信が失敗すると、次の計測でも超過していれば再試行します。メーターとの通信が途切れた場合は再接続します。
- 2600 W を 100 V で換算すると 26 A です。力率や各相の実測電流は反映されません。逆潮流時は買電側の電流を 0 A として扱います。[ラトックシステムのBルート通信資料](https://www.ratocsystems.com/sol/wp-content/uploads/2023/07/wsuha_broute.pdf)

## macOS・Linux で Homebrew サービスとして実行

```sh
brew install legnoh/tap/smart-meter-monitor
config_dir="$(brew --prefix)/etc/smart-meter-monitor"
(umask 077; cp -n "$config_dir/config.example.toml" "$config_dir/config.toml")
smart-meter-monitor --list-ports
```

`$config_dir/config.toml` にポート、Bルート認証情報、Discord Webhook URL を入力します。Linux で `/dev/serial/by-id/` に対象のリンクがあれば、抜き差しに備えてそのパスを `port` に指定できます。Linux ではサービスを起動するユーザーにポートの読み書き権限が必要です。Debian や Ubuntu でポートのグループが `dialout` の場合は、ユーザーをそのグループに追加し、ログインし直します。

手動で監視を実行している場合は終了してから、サービスを起動します。

```sh
smart-meter-monitor --config "$config_dir/config.toml" --check-config
brew services start legnoh/tap/smart-meter-monitor
brew services info legnoh/tap/smart-meter-monitor
tail -f "$(brew --prefix)/var/log/smart-meter-monitor.log"
```

通常の `brew services start` はログイン時に起動するよう登録します。Linux では systemd のユーザーサービスが利用できる環境が必要です。設定変更後は `brew services restart legnoh/tap/smart-meter-monitor`、停止は `brew services stop legnoh/tap/smart-meter-monitor` を使います。[Homebrew のサービス仕様](https://docs.brew.sh/Manpage#services-subcommand)

Linux 32ビット ARMv7 用の単一バイナリは [GitHub Releases](https://github.com/legnoh/smart-meter-monitor/releases) から取得できます。
