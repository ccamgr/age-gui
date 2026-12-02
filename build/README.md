# 同梱 age の取得

`fetch-age.ps1` は PowerShell 7 と `sigsum-verify` を使用する。公式の [Sigsum 手順](https://github.com/FiloSottile/age/blob/main/SIGSUM.md)に記載された信頼鍵を `age-sigsum-keys.pub` に固定している。Sigsum v0.13.1 同梱の `sigsum-generic-2025-1` ポリシーを `age-sigsum-policy.txt` に固定し、Windows での組み込みポリシー読み込み問題を回避する。キーやポリシーの変更は公式情報を別途確認してレビューする。

```powershell
./build/fetch-age.ps1 -Architecture amd64 -Destination ./dist/age
```

固定バージョンの公式アーカイブと証明を取得し、検証成功後に `age.exe` と配布物内のライセンス全文を新規作成する。取得・検証・出力のいずれかが失敗すればエラーとし、未検証のアーカイブを展開しない。出力先は空のビルド用ディレクトリを指定する。

開発時に PowerShell 7.5.13（Linux）と sigsum-verify 0.13.1 で v1.3.2 の取得・検証を実行し、出力した実行ファイルとライセンスが公式 ZIP 内の該当ファイルと一致することを確認した。Windows 上での同じ手順の確認は別途必要。

このスクリプト単体は配布物全体の完成を意味しない。検証ツール自体の固定・検証、更新確認、Windows での統合テストは別途必要。

## 配布物の組み立て（未実機検証）

Windows 上で Go、PowerShell 7、Sigsum 検証ツール、Inno Setup、MSVC の C++ 開発環境と MakeAppx・SignTool を含む Windows SDK を用意し、MSVC の開発者環境で存在しない出力先を指定する。

```powershell
$password = Read-Host 'PFX password' -AsSecureString
./build/package.ps1 -OutputDirectory C:\build\age-gui -PfxPath C:\private\amgr-development.pfx -PfxPassword $password -PublicCertPath C:\private\amgr-development.cer
ISCC /DSourceDir=C:\build\age-gui build\installer.iss
```

`package.ps1` は検証済み age と GUI、手動解除手順を含む README、第三者ライセンスを配置する。テストは `build/test.ps1` で別途実行する。インストーラーはインストール時に操作ユーザーの右クリック登録を選択できる。アンインストーラーの昇格先が別ユーザーの場合、Windows の制約により自動解除がそのユーザーに作用するため、削除前に各利用者が設定画面から解除すること。共有インストールで他ユーザーの登録が残った場合も各ユーザーで解除する。実機で登録・解除・アップグレードを検証するまで配布用として完成していない。

インストーラーの Inno Setup `AppId` は `cc.amgr.apps.age-gui`。これは将来 MSIX を利用する場合の Windows パッケージ ID とは別の設定である。開発版の旧 GUID を使うインストーラーを既に導入した場合は、この変更を上書きアップグレードと認識できないため、旧版を先にアンインストールする。

GitHub Actions の `Test Windows` は push と pull request でテストを実行する。配布物を作成する `Build Windows Installer` は Actions 画面から手動実行し、インストーラーのビルドと再インストール検証が成功した場合に `age-gui-windows-amd64` アーティファクトをアップロードする。実行結果の Summary にあるダウンロードリンクから ZIP を取得できる（GitHub にログインが必要）。ZIP には `age-gui-setup.exe` と `amgr-development.cer` が入る。

ごみ箱の実移動テスト `TestMoveToRecycleIntegration` は `AGE_GUI_TEST_RECYCLE=1` を設定した Windows の対話可能なテストアカウントで別途実行する。GitHub-hosted Windows runner 上ではシェルからごみ箱移動の確認を受け取れず失敗したため、自動ビルドでは有効化していない。移動未確認時に元ファイルを残す失敗処理は維持している。

更新時に Explorer を終了させないよう、右クリック拡張 DLL はパッケージバージョンごとの名前で配置する。同じビルドを再インストールする場合は既存 DLL を上書きしない。CI では旧 DLL を使用中に見立ててロックした状態で再インストールするテストを実行する。古い DLL はアンインストール時に削除を試みるが、使用中の場合や権限によっては残る可能性がある。

GUI 統合テストは実行中の画面を操作できる環境が必要。Windows のテストワークフローでは、一時的なテスト用実行ファイルを作成して検証する。

`cmd/age-gui/app_windows_amd64.syso` は `cmd/age-gui/app.manifest` を埋め込んだリソースで、変更時は `build` ディレクトリで `x86_64-w64-mingw32-windres -i app.rc -O coff -o ../cmd/age-gui/app_windows_amd64.syso` を実行して更新する。配布用ビルドでは生成された実行ファイルのマニフェストをテストする。

開発用 sparse package は固定の証明書で署名する。証明書はリポジトリに置かず、パスワード付き PFX とそのパスワードは GitHub Actions Secrets の `AMGR_DEV_SIGNING_PFX_BASE64`（PFX の Base64）と `AMGR_DEV_SIGNING_PFX_PASSWORD`、公開証明書は Actions Variables の `AMGR_DEV_SIGNING_CERT_BASE64`（CER の Base64）に登録する。ビルド時に公開証明書と PFX が一致することを確認する。秘密鍵は成果物やリポジトリに含めない。外部からの PR を含むすべての PR では署名とインストーラー生成を行わず、テストのみ実行する。署名付き成果物を作るワークフローでは設定がなければ失敗する。手動ビルドの MSIX バージョンは実行番号・試行回数から生成し、ローカルでは `-PackageVersion` で更新時に増加する値を明示する。パッケージの生成・署名と Windows での登録は未検証。

証明書の発行者名は `CN=cc.amgr.development` で、複数の開発アプリで共用できる。各アプリは別のパッケージ名を使用し、MSIX マニフェストの Publisher はこの証明書の Subject と一致させる。共通鍵が漏れた場合は利用している開発アプリすべてに影響するため、Secrets を使えるリポジトリと利用者を限定する。

PFX の保管場所を `PFX_FILE`、パスワードを記録したファイルを `PASSWORD_FILE`、公開証明書を `CERT_FILE`、対象リポジトリを `OWNER/REPOSITORY` とした Linux での登録例（事前に `gh auth login` が必要）:

```sh
base64 -w 0 "$PFX_FILE" | gh secret set AMGR_DEV_SIGNING_PFX_BASE64 --repo OWNER/REPOSITORY
gh secret set AMGR_DEV_SIGNING_PFX_PASSWORD --repo OWNER/REPOSITORY < "$PASSWORD_FILE"
base64 -w 0 "$CERT_FILE" | gh variable set AMGR_DEV_SIGNING_CERT_BASE64 --repo OWNER/REPOSITORY
```

PFX とパスワードはバックアップを含め安全な場所に保管する。公開証明書を更新する際は Secrets と Variable を更新し、利用者が新しい公開証明書を明示的に信頼し直す必要がある。GitHub Organization では `--repo OWNER/REPOSITORY` の代わりに `--org ORGANIZATION --repos age-gui,other-app` を使い、共通設定の利用先を限定できる。個人アカウントには全リポジトリ共通の Actions Secret はない。
