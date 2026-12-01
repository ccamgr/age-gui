# Explorer 複数選択ブリッジ（開発中）

この DLL は Explorer の `IShellExtInit` / `IContextMenu` を実装し、選択されたファイルシステム上の項目を一つの `age-gui.exe` プロセスへ渡す。暗号処理や設定は Go アプリ側が担当する。長すぎて Windows のコマンドラインへ収まらない選択は、途中で切り詰めずエラーにする。

Windows 64-bit の C++ 開発環境でのビルド例：

```powershell
cl /nologo /std:c++17 /EHsc /utf-8 /MT /LD shell-extension\age_shell.cpp /Fe:age-shell.dll /link ole32.lib shell32.lib uuid.lib
```

Linux の MinGW-w64 では次のビルドが可能：

```sh
x86_64-w64-mingw32-g++ -std=c++17 -Wall -Wextra -shared -static -o age-shell.dll shell-extension/age_shell.cpp -lole32 -lshell32 -luuid
```

MinGW-w64 のクロスコンパイルと DLL のエクスポート確認は実施済み。配布ビルドとユーザー単位の登録処理に接続しているが、Windows Explorer 上での動作、複数選択、長いパス、アンインストールを検証する必要がある。Windows 11 の新メニューへの表示を保証するものではない。
