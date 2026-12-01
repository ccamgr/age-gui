// Standalone tests for the Explorer bridge. No registry or user files change.
#include "age_shell.cpp"
#include <cstdio>
#include <cstring>

static int failures = 0;
static void check(bool value, const char* message) {
    if (!value) { std::fprintf(stderr, "FAIL: %s\n", message); ++failures; }
}

class DropData final : public IDataObject {
    std::vector<std::wstring> names_;
public:
    explicit DropData(std::vector<std::wstring> names) : names_(std::move(names)) {}
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        *out = nullptr;
        if (iid != IID_IUnknown && iid != IID_IDataObject) return E_NOINTERFACE;
        *out = static_cast<IDataObject*>(this); return S_OK;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return 1; }
    ULONG STDMETHODCALLTYPE Release() override { return 1; }
    HRESULT STDMETHODCALLTYPE GetData(FORMATETC* format, STGMEDIUM* medium) override {
        if (!format || !medium || format->cfFormat != CF_HDROP) return DV_E_FORMATETC;
        size_t chars = 1;
        for (const auto& n : names_) chars += n.size() + 1;
        HGLOBAL memory = GlobalAlloc(GMEM_MOVEABLE | GMEM_ZEROINIT, sizeof(DROPFILES) + chars * sizeof(wchar_t));
        if (!memory) return E_OUTOFMEMORY;
        auto* drop = static_cast<DROPFILES*>(GlobalLock(memory));
        if (!drop) { GlobalFree(memory); return E_OUTOFMEMORY; }
        drop->pFiles = sizeof(DROPFILES); drop->fWide = TRUE;
        auto* out = reinterpret_cast<wchar_t*>(reinterpret_cast<char*>(drop) + sizeof(DROPFILES));
        for (const auto& n : names_) { std::memcpy(out, n.c_str(), (n.size() + 1) * sizeof(wchar_t)); out += n.size() + 1; }
        *out = 0;
        GlobalUnlock(memory);
        medium->tymed = TYMED_HGLOBAL; medium->hGlobal = memory; medium->pUnkForRelease = nullptr;
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE GetDataHere(FORMATETC*, STGMEDIUM*) override { return E_NOTIMPL; }
    HRESULT STDMETHODCALLTYPE QueryGetData(FORMATETC*) override { return E_NOTIMPL; }
    HRESULT STDMETHODCALLTYPE GetCanonicalFormatEtc(FORMATETC*, FORMATETC*) override { return E_NOTIMPL; }
    HRESULT STDMETHODCALLTYPE SetData(FORMATETC*, STGMEDIUM*, BOOL) override { return E_NOTIMPL; }
    HRESULT STDMETHODCALLTYPE EnumFormatEtc(DWORD, IEnumFORMATETC**) override { return E_NOTIMPL; }
    HRESULT STDMETHODCALLTYPE DAdvise(FORMATETC*, DWORD, IAdviseSink*, DWORD*) override { return OLE_E_ADVISENOTSUPPORTED; }
    HRESULT STDMETHODCALLTYPE DUnadvise(DWORD) override { return OLE_E_ADVISENOTSUPPORTED; }
    HRESULT STDMETHODCALLTYPE EnumDAdvise(IEnumSTATDATA**) override { return OLE_E_ADVISENOTSUPPORTED; }
};

static void test_quote(const std::wstring& input) {
    std::wstring command = L"program.exe " + quote(input);
    int argc = 0;
    LPWSTR* argv = CommandLineToArgvW(command.c_str(), &argc);
    check(argv != nullptr && argc == 2 && input == argv[1], "argument quoting round trip");
    if (argv) LocalFree(argv);
}

static void test_menu(std::vector<std::wstring> names, UINT expected) {
    auto* extension = new Extension();
    DropData data(std::move(names));
    check(SUCCEEDED(extension->Initialize(nullptr, &data, nullptr)), "initialize selection");
    HMENU menu = CreatePopupMenu();
    check(menu != nullptr, "create menu");
    if (menu) {
        HRESULT result = extension->QueryContextMenu(menu, 0, 100, 110, 0);
        check(SUCCEEDED(result) && HRESULT_CODE(result) == expected, "expected menu count");
        check(GetMenuItemCount(menu) == static_cast<int>(expected), "menu items inserted");
        DestroyMenu(menu);
    }
    extension->Release();
}

static void test_multiple_arguments() {
    const std::wstring exe = L"C:\\Program Files\\age GUI\\age-gui.exe";
    const std::vector<std::wstring> files = {L"C:\\one file.txt", L"C:\\folder\\", L"C:\\日本語.age"};
    std::wstring command;
    check(build_command(exe, files, false, command), "multiple-file command fits");
    int argc = 0;
    LPWSTR* argv = CommandLineToArgvW(command.c_str(), &argc);
    bool valid = argv && argc == 5 && exe == argv[0] && std::wstring(L"--encrypt") == argv[1];
    if (valid) for (size_t i = 0; i < files.size(); ++i) valid = valid && files[i] == argv[i + 2];
    check(valid, "all selected paths survive command parsing");
    if (argv) LocalFree(argv);
    check(!build_command(exe, {std::wstring(32767, L'x')}, false, command), "oversize command rejected");
}

int wmain() {
    test_quote(L"C:\\folder with spaces\\file.txt");
    test_quote(L"C:\\folder with spaces\\");
    test_quote(L"C:\\日本語\\test.age");
    test_quote(L"a\\\"b");
    test_menu({L"C:\\one.age", L"C:\\two.AGE"}, 2);
    test_menu({L"C:\\one.age", L"C:\\two.txt"}, 1);
    test_multiple_arguments();
    check(DllCanUnloadNow() == S_OK, "COM objects released");
    return failures == 0 ? 0 : 1;
}
