// Exercise the packaged DLL in a disposable process through its COM ABI.
#define COBJMACROS
#include <windows.h>
#include <shlwapi.h>
#include <propsys.h>
#include <thumbcache.h>
#include <stdio.h>

static const GUID id = {0x852c1e8d,0x66b2,0x48d3,{0x94,0x99,0xf0,0xff,0xf1,0x13,0x95,0xf8}};
static const GUID initialize = {0xb824b49d,0x22ac,0x4161,{0xac,0x8a,0x99,0x16,0xe8,0xfa,0x3f,0x7f}};
static const GUID thumbnail = {0xe357fccd,0xa995,0x4576,{0xb0,0x1f,0x23,0x46,0x30,0x15,0x4e,0x96}};
typedef HRESULT (WINAPI *GetFactory)(REFCLSID, REFIID, void**);
#define CHECK(call) do{ HRESULT hr = (call); if(FAILED(hr)){fprintf(stderr,"Thumbnail check failed at %d: %08lx\n",__LINE__,(unsigned long)hr);return 1;} }while(0)
int wmain(int argc,wchar_t **argv) {
    if (argc != 3) return 2;
    CHECK(CoInitializeEx(NULL, COINIT_APARTMENTTHREADED));
    HMODULE dll=LoadLibraryW(argv[1]);
    if (!dll) return 3;
    GetFactory factory=(GetFactory)GetProcAddress(dll,"DllGetClassObject");
    if (!factory) return 4;
    IClassFactory *cls=NULL;
    CHECK(factory(&id,&IID_IClassFactory,(void**)&cls));
    IInitializeWithStream *reader=NULL;
    CHECK(IClassFactory_CreateInstance(cls,NULL,&initialize,(void**)&reader));
    IStream *stream=NULL;
    CHECK(SHCreateStreamOnFileEx(argv[2],STGM_READ|STGM_SHARE_DENY_NONE,0,FALSE,NULL,&stream));
    CHECK(IInitializeWithStream_Initialize(reader,stream,STGM_READ));
    IStream_Release(stream);
    IThumbnailProvider *provider=NULL;
    CHECK(IInitializeWithStream_QueryInterface(reader,&thumbnail,(void**)&provider));
    IInitializeWithStream_Release(reader);
    WTS_ALPHATYPE alpha;
    HBITMAP bmp=NULL;
    CHECK(IThumbnailProvider_GetThumbnail(provider,200,&bmp,&alpha));
    BITMAP info={0};
    if(!bmp||!GetObjectW(bmp,sizeof(info),&info)||info.bmWidth<=0||info.bmWidth>200||info.bmHeight<=0||info.bmHeight>200||info.bmBitsPixel!=32||alpha!=WTSAT_ARGB) return 5;
    printf("Thumbnail verified: %ld x %ld, %d bpp\n",info.bmWidth,info.bmHeight,info.bmBitsPixel);
    DeleteObject(bmp);
    IThumbnailProvider_Release(provider);
    IClassFactory_Release(cls);
    CoUninitialize();
    return 0;
}
