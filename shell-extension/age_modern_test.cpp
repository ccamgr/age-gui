#include "age_modern.cpp"
#include <cstdio>

int wmain() {
    for (bool decrypt : {false, true}) {
        IClassFactory* factory = nullptr;
        HRESULT hr = DllGetClassObject(decrypt ? CLSID_AgeDecrypt : CLSID_AgeEncrypt, IID_IClassFactory, reinterpret_cast<void**>(&factory));
        if (FAILED(hr) || !factory) return 1;
        IExplorerCommand* command = nullptr;
        hr = factory->CreateInstance(nullptr, IID_IExplorerCommand, reinterpret_cast<void**>(&command));
        factory->Release();
        if (FAILED(hr) || !command) return 2;
        PWSTR title = nullptr;
        GUID id{};
        hr = command->GetTitle(nullptr, &title);
        bool valid = SUCCEEDED(hr) && title && std::wstring(title) == (decrypt ? L"age で復号" : L"age で暗号化");
        CoTaskMemFree(title);
        valid = valid && SUCCEEDED(command->GetCanonicalName(&id)) && id == (decrypt ? CLSID_AgeDecrypt : CLSID_AgeEncrypt);
        command->Release();
        if (!valid) return 3;
    }
    return DllCanUnloadNow() == S_OK ? 0 : 4;
}
