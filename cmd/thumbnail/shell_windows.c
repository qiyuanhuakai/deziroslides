//go:build windows && cgo

#define COBJMACROS
#include <windows.h>
#include <objbase.h>
#include <propsys.h>
#include <thumbcache.h>
#include <stdint.h>
#include "_cgo_export.h"

static const GUID clsid = {0x852c1e8d,0x66b2,0x48d3,{0x94,0x99,0xf0,0xff,0xf1,0x13,0x95,0xf8}};
static const GUID streamIID = {0xb824b49d,0x22ac,0x4161,{0xac,0x8a,0x99,0x16,0xe8,0xfa,0x3f,0x7f}};
static const GUID thumbnailIID = {0xe357fccd,0xa995,0x4576,{0xb0,0x1f,0x23,0x46,0x30,0x15,0x4e,0x96}};

int dz_read(void *ptr, int64_t offset, void *buffer, unsigned int size) {
    IStream *file = (IStream *)ptr;
    LARGE_INTEGER pos;
    pos.QuadPart = offset;
    ULONG n = 0;
    if (FAILED(IStream_Seek(file, pos, STREAM_SEEK_SET, NULL))) return -1;
    if (FAILED(IStream_Read(file, buffer, size, &n))) return -1;
    return (int)n;
}
void *dz_bitmap(int w, int h, void *bgra) {
    BITMAPINFO info = {0};
    info.bmiHeader.biSize = sizeof(BITMAPINFOHEADER);
    info.bmiHeader.biWidth = w;
    info.bmiHeader.biHeight = -h;
    info.bmiHeader.biPlanes = 1;
    info.bmiHeader.biBitCount = 32;
    info.bmiHeader.biCompression = BI_RGB;
    void *bits = NULL;
    HBITMAP bmp = CreateDIBSection(NULL, &info, DIB_RGB_COLORS, &bits, NULL, 0);
    if (bmp && bits) memcpy(bits, bgra, (size_t)w * h * 4);
    return bmp;
}

typedef struct {
    IInitializeWithStream init;
    IThumbnailProvider thumb;
    LONG refs;
    IStream *file;
} Provider;

static HRESULT query(Provider *p, REFIID id, void **out) {
    if (!out) return E_POINTER;
    *out = NULL;
    if (IsEqualIID(id, &IID_IUnknown) || IsEqualIID(id, &streamIID)) *out = &p->init;
    else if (IsEqualIID(id, &thumbnailIID)) *out = &p->thumb;
    else return E_NOINTERFACE;
    InterlockedIncrement(&p->refs);
    return S_OK;
}
static ULONG release(Provider *p) {
    LONG refs = InterlockedDecrement(&p->refs);
    if (!refs) {
        if (p->file) IStream_Release(p->file);
        CoTaskMemFree(p);
    }
    return (ULONG)refs;
}
#define IMPL_UNKNOWN(T, member) \
static HRESULT STDMETHODCALLTYPE member##_query(T *self, REFIID iid, void **out) { \
    return query(CONTAINING_RECORD(self, Provider, member), iid, out); \
} \
static ULONG STDMETHODCALLTYPE member##_addref(T *self) { \
    return InterlockedIncrement(&CONTAINING_RECORD(self, Provider, member)->refs); \
} \
static ULONG STDMETHODCALLTYPE member##_release(T *self) { \
    return release(CONTAINING_RECORD(self, Provider, member)); \
}
IMPL_UNKNOWN(IInitializeWithStream, init)
IMPL_UNKNOWN(IThumbnailProvider, thumb)

static HRESULT STDMETHODCALLTYPE initialize(IInitializeWithStream *self, IStream *file, DWORD mode) {
    Provider *p = CONTAINING_RECORD(self, Provider, init);
    if (!file) return E_INVALIDARG;
    if (p->file) return HRESULT_FROM_WIN32(ERROR_ALREADY_INITIALIZED);
    IStream_AddRef(file);
    p->file = file;
    return S_OK;
}
static HRESULT STDMETHODCALLTYPE thumbnail(IThumbnailProvider *self, UINT side, HBITMAP *out, WTS_ALPHATYPE *alpha) {
    if (!out || !alpha) return E_POINTER;
    *out = NULL;
    *alpha = WTSAT_UNKNOWN;
    Provider *p = CONTAINING_RECORD(self, Provider, thumb);
    if (!p->file || !side) return E_INVALIDARG;
    STATSTG stat;
    HRESULT hr = IStream_Stat(p->file, &stat, STATFLAG_NONAME);
    if (FAILED(hr)) return hr;
    *out = (HBITMAP)dz_cover(p->file, stat.cbSize.QuadPart, side);
    if (!*out) return E_FAIL; // Explorer falls back to the file's registered icon.
    *alpha = WTSAT_ARGB;
    return S_OK;
}
static IInitializeWithStreamVtbl initMethods = {init_query, init_addref, init_release, initialize};
static IThumbnailProviderVtbl thumbMethods = {thumb_query, thumb_addref, thumb_release, thumbnail};

static HRESULT STDMETHODCALLTYPE factoryQuery(IClassFactory *self, REFIID iid, void **out) {
    if (!out) return E_POINTER;
    *out = NULL;
    if (!IsEqualIID(iid, &IID_IUnknown) && !IsEqualIID(iid, &IID_IClassFactory)) return E_NOINTERFACE;
    *out = self;
    return S_OK;
}
static ULONG STDMETHODCALLTYPE factoryAdd(IClassFactory *self) {return 2;}
static ULONG STDMETHODCALLTYPE factoryRelease(IClassFactory *self) {return 1;}
static HRESULT STDMETHODCALLTYPE createInstance(IClassFactory *self, IUnknown *outer, REFIID iid, void **out) {
    if (!out) return E_POINTER;
    *out = NULL;
    if (outer) return CLASS_E_NOAGGREGATION;
    Provider *p = CoTaskMemAlloc(sizeof(Provider));
    if (!p) return E_OUTOFMEMORY;
    p->init.lpVtbl = &initMethods;
    p->thumb.lpVtbl = &thumbMethods;
    p->refs = 1;
    p->file = NULL;
    HRESULT hr = query(p, iid, out);
    release(p);
    return hr;
}
static HRESULT STDMETHODCALLTYPE lockServer(IClassFactory *self, BOOL lock) {return S_OK;}
static IClassFactoryVtbl factoryMethods = {factoryQuery, factoryAdd, factoryRelease, createInstance, lockServer};
static IClassFactory factory = {&factoryMethods};
__declspec(dllexport) HRESULT WINAPI DllGetClassObject(REFCLSID id, REFIID iid, void **out) {
    if (!IsEqualCLSID(id, &clsid)) return CLASS_E_CLASSNOTAVAILABLE;
    return factoryQuery(&factory, iid, out);
}
// The Go runtime stays loaded for the lifetime of the isolated COM host.
__declspec(dllexport) HRESULT WINAPI DllCanUnloadNow(void) {return S_FALSE;}
