// Fetch only the previous public installer for this runner. Authenticate the
// exact bytes against the release digests before executing anything.
import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

const baselines = {
  "0.4.19": {
    "linux-amd64.deb":
      "8458eb472b47ddc2a3bec47d3a4d214dc12739e936c859c73992e1cfe9ecbf59",
    "linux-arm64.deb":
      "659091a6541d694a553f166bbfbaa1a4497cb08565421bbfe6fe6705e4c320a6",
    "windows-amd64-setup.exe":
      "fc6f549a14337fee03505755d34fadea59bc5e0e26531c81f5221612dfe80a26",
    "windows-arm64-setup.exe":
      "d4c52cd73e9c8935fd514b171e9fec4ba8745653896f82d297167074d39e1288",
  },
  "0.4.18": {
    "linux-amd64.deb":
      "8bd7ca7d0254d761273744f5ea3bd669e0f149f781af3f649a72f972bda3321e",
    "linux-arm64.deb":
      "fa04b863f8f04f0e191e1f71bd2e8de5d11d577d8e58254e6c50d7417d19de3f",
    "windows-amd64-setup.exe":
      "f6470b0963ca37901b0a24ca7b5b13b063ef6b15f0a91bab4c350e8af9a5ada6",
    "windows-arm64-setup.exe":
      "ce44753c9e45376f8a564786558c8867773271e3346bb0c79891fe9b6fdfdb4f",
  },
  "0.4.17": {
    "linux-amd64.deb":
      "183c1ca17352b653001841c29f7fba63b8615635bf2e979155b94394c57de907",
    "linux-arm64.deb":
      "c87f0a17a23eab1021f15a79b516fa971aec6336fce780731434e6f62aa222e0",
    "windows-amd64-setup.exe":
      "95db0ad06683f39744c6d7a1463b55ef4961466ca9d1357481001aa19ea63847",
    "windows-arm64-setup.exe":
      "155b3a502a396982ccdf260a061fd28cfc8721105dfc5439f3782d2b5c4a261a",
  },
  "0.4.16": {
    "linux-amd64.deb":
      "81da49a2058d107223b457c3fa470daa24a6fad2cfeb52001576b4841eaa5dd5",
    "linux-arm64.deb":
      "9e5758e1a80731c309427442d2d105277191a0e685020e772e9d1cdf83a56346",
    "windows-amd64-setup.exe":
      "5100f3712996efb4b8d1e927449ab515a0b6bb169da640ae8149e4275e321946",
    "windows-arm64-setup.exe":
      "1e5de20879a477142e7e2477cc9b3a60bb642f36c825658b62aa8b13d7749b2f",
  },
  "0.4.15": {
    "linux-amd64.deb":
      "a43b6007bd8f2c01ddde91cc26885d955d8562a304c55073ed2c8d72e01adb0c",
    "linux-arm64.deb":
      "40fa3986c1c20b33b16034bdd119c94fcf54d547c25508207732d6ca68ea3cb2",
    "windows-amd64-setup.exe":
      "33553a0298f18319bd75b0921eb7b30aa63fee4d9db3ed30016bac958e458d7b",
    "windows-arm64-setup.exe":
      "a7b05d5ecb987ed084176affb75dc6fb0ef6ec9e2f80ff45635a9ad770fcabab",
  },
  "0.4.14": {
    "linux-amd64.deb":
      "b9fbdd9d13d475b37b1646426b8944bf3825b774316cf0db19792dbdc8892185",
    "linux-arm64.deb":
      "bf1de3a9e79cd92b26951f34c5fce3595f697c734ff52182d1661c416b909005",
    "windows-amd64-setup.exe":
      "446a11daf7dbefdfacac797d46e9f6d978f233a2f85a92d5fc9630ab60efeacf",
    "windows-arm64-setup.exe":
      "b09ac068eae1b4685ac791302ed9ec084e00369bd4dbde843ee0573455035757",
  },
  "0.4.13": {
    "linux-amd64.deb":
      "710f2e72df5b0cd58648f1906ab86fb0163ec70d4210b6050c5318a5a05c5369",
    "linux-arm64.deb":
      "ebca22a086c20c46c18b21be5ffa1fa7faeff2d953fa6324cd0af30b982610b8",
    "windows-amd64-setup.exe":
      "fea903cfc27b8cc32a307a584d149c722e4cc3473914d6cf9795b9c84ca92d30",
    "windows-arm64-setup.exe":
      "61a2f307a9c1cc20bd0631939696a8032671080939dadd1a3630cbe1579fabb3",
  },
  "0.4.12": {
    "linux-amd64.deb":
      "579649f51f8f45b78b6913877eb7f617b14940c1e33b68f3a9b4ddda517330a8",
    "linux-arm64.deb":
      "ac2e8ea2f4517d66b9cf80384774aef6876e2d3c44650a2aff24bfe49ca62db0",
    "windows-amd64-setup.exe":
      "9ce8feeb489c0756a1eec87461c01afb417cb7fb8c0ba822e31890294ffdd2de",
    "windows-arm64-setup.exe":
      "b80a2c5330bfa70774ba1e845890e7c7cf95634fe198b1ebc9eed865e3e1af80",
  },
  "0.4.11": {
    "linux-amd64.deb":
      "c216047b09cf7efaa3483c6529341cab278ab2631dec441c08f43bd494074863",
    "linux-arm64.deb":
      "6fe25e6ec100308a3e32aec31a75aceebc1c952823a440f6821ed0afb67df800",
    "windows-amd64-setup.exe":
      "90f4b3801edc6440f5c316187af2c8e3647a2a83e630cd198256a4a54d0d5f4e",
    "windows-arm64-setup.exe":
      "983daff83896ae93763653b526e7967ebef1b00236abf77e4b9cfa73cb21dc1e",
  },
  "0.4.10": {
    "linux-amd64.deb":
      "1229c2f5facdf80646c7b888421cd8952f29fbcf21e431b877d4d07648d21774",
    "linux-arm64.deb":
      "a0d2c3b16c8af89e50074e5d25c401e12ef11a6d6d3a6cd4a4ae6a076a884bc0",
    "windows-amd64-setup.exe":
      "b6c5920385dd87b984aed58f22ae046c563d76e3e2dd8be8575049407d0213f0",
    "windows-arm64-setup.exe":
      "2dee9b963f94dac777d024000cb008988a59960175f06f77c239d10382077716",
  },
  "0.4.9": {
    "linux-amd64.deb":
      "8995a926c8446ff1329245c20da2471553b70958255fae61ab0432d860239327",
    "linux-arm64.deb":
      "d760b8bbcddf95fce85e62c8a381744d090ba8ee67e84d9f78fb22adb9425921",
    "windows-amd64-setup.exe":
      "396c0bf870c926ccebb274ac9677b9ee1c9f90473c0bf1342505c558eae61b22",
    "windows-arm64-setup.exe":
      "c5a95b67c1badaf8654a7656505863c087b800c61cc98da17f35a815cc55b590",
  },
  "0.4.8": {
    "linux-amd64.deb":
      "64a077ca09090d96849d498ed92d772135b4ff202a7ced08c844727e18070437",
    "linux-arm64.deb":
      "c182e84e33ebb2f8c314605c1ce888328ddedc83734c0e110981d6a0b309a7bb",
    "windows-amd64-setup.exe":
      "bc608e88b79110ad52f89e557bdf4201698d62cf6cf672592e02d989ba763186",
    "windows-arm64-setup.exe":
      "92ac3702f011b19412e06cbcd5155d20b767775cf2e3f7a6a93ea6f76838bd61",
  },
  "0.4.7": {
    "linux-amd64.deb":
      "4a8fa703eced75382a8e085e7690bcab2e8b5a4c010f0ad529b64eeb7260ee10",
    "linux-arm64.deb":
      "71b8dcadc41c59967d8696ad49183a848098e2e1ed2fef4bf30f2540c13ebe6b",
    "windows-amd64-setup.exe":
      "6718b0d3e887330ed6d6fa3f0440669eb0420a7cb987fda064b97cf8a5fafaa0",
    "windows-arm64-setup.exe":
      "adc548685042d9546957203f1472507cf79dec512df8de9230c116a21dc8d7e1",
  },
  "0.4.6": {
    "linux-amd64.deb":
      "7e1e6a6d8e349f4ac8cae7d0ab4c19373847b9686e2b817685f338c4ba565426",
    "linux-arm64.deb":
      "16ec97c0285aae08c7ac4796fb6b55187ef5f2b3f8e103711d6b32e6f7dd891e",
    "windows-amd64-setup.exe":
      "eed4533cae25a070b49f2c982c5b8008e268eb913af512c34e3f05e3cf53e2e8",
    "windows-arm64-setup.exe":
      "44d240ebb6750c8bb9fafe0049a728c15fe08c907d08aa58b2601193df8c7257",
  },
  "0.4.5": {
    "linux-amd64.deb":
      "a9860d6d178673c219edcb78af73f0b51b9f5f747986d062ceb6f4b86fb33b35",
    "linux-arm64.deb":
      "938ec49b4d0946798594686cd7ef1aec90a0e49fd567bdeed15a9f13cefe1a38",
    "windows-amd64-setup.exe":
      "7be36b5ff7779461b7d14e061c9688d4558b21082616665844414af14c97aaba",
    "windows-arm64-setup.exe":
      "da3c5a21c1fafcceadae1cda189754ea29e9460efa5a8c3612bcbf617e119d60",
  },
  "0.4.4": {
    "linux-amd64.deb":
      "f37150c5e09527d0239e9677feba6ad01b5fae16b57b0d3114a3f78c1bb5cde0",
    "linux-arm64.deb":
      "d96b6ec82c902bf6cfa5fc42986fb4e4b4336ba5e0e2d5e0365473ed86a525bd",
    "windows-amd64-setup.exe":
      "381c9a0f5c048f706d85af1e03d88f4dc703d5b025069473e9401a3e234ae526",
    "windows-arm64-setup.exe":
      "5934b4ab620129b2198a223e70fd0603885c9877d0e098b83db2b81453ae53e7",
  },
  "0.4.3": {
    "linux-amd64.deb":
      "d6d396027915ce30d63c71b089457cf7db345e0bf0c08cc78336e12df054479f",
    "linux-arm64.deb":
      "d30b2748b008cddf37a42c30b560ff22ddca7551416b496ed03e9550babc2490",
    "windows-amd64-setup.exe":
      "8578923d869ccc318441075904482d3819e5397e926b4b71dbbda6dad49a0d9b",
    "windows-arm64-setup.exe":
      "de257e8ce58d650b136e11515981c0f21024ba64bbc7532d01d0c312513c0bc4",
  },
  "0.4.2": {
    "linux-amd64.deb":
      "dfc484cbf2d7fe34210d803a707f4353ec80e057892ddce8d388f6d2bb8ba4ab",
    "linux-arm64.deb":
      "18c0673a0e6f676897ae4d6fb574d1e099f27b1922ca7a6719c3feb5f6aab1d8",
    "windows-amd64-setup.exe":
      "c22b182f48dfdffc0d506ec976d75ea19617f84bc710d0c98f4cd6644f414f34",
    "windows-arm64-setup.exe":
      "5ca0dfb0ee406037a2bc3828ff0259b54731f85a81c5ab4bf8097a5956d2cca5",
  },
  "0.4.1": {
    "linux-amd64.deb":
      "a94739416be1b0063066f151f3469b89baa6f5f7274c40a7d0b336ca965c562e",
    "linux-arm64.deb":
      "3466139f594e9be0ef0f02070ce2f8b8106ca552cb2591463d1ae7e09ccb8fab",
    "windows-amd64-setup.exe":
      "19af3edde3853db76c077a01ee99500014ef986f14bf914aebaa8c4f216b030d",
    "windows-arm64-setup.exe":
      "e0e734dac0c8b09c64298db34f28109a02732b2a759d61e40c91fad9d5d887df",
  },
  "0.4.0": {
    "linux-amd64.deb":
      "5da7949d1d94c813039e0bd58e65eeb8c078316a6a2a33a56be4565fe1bf8f46",
    "linux-arm64.deb":
      "535eed05e4cd2cd8abbc5cfa4b5c0263a83a98881a826504cb3d0b4efe8c2c9c",
    "windows-amd64-setup.exe":
      "14154ec26885676ddfff2693c6f570b485875041edcad4aa74b7d425ebbbb11c",
    "windows-arm64-setup.exe":
      "7d3836c580d413b9714bf6c0bf25f888e73a0785bdee0719bf3632c44e6736e5",
  },
  "0.3.7": {
    "linux-amd64.deb":
      "06581f1593162949b68ef64ac2be7cd3f13095a6ca1871514caf3649346c2165",
    "linux-arm64.deb":
      "4a2627c65e43626927eaa29e342f7310dd3f81b7d91a9af9432d5cf4f8f0291d",
    "windows-amd64-setup.exe":
      "ae590536aba9d42dad8fb75593e684f819849eb2654dbb1a41765086a655cc2e",
    "windows-arm64-setup.exe":
      "f160053f5a6993e51c60b4fbc649f58fbe60528a12dd90bd30c8bc27f95ceddb",
  },
  "0.3.6": {
    "linux-amd64.deb":
      "92a5aacde09dcc24799f83efe78e4fae9357e670889e64499c301422e8f55b18",
    "linux-arm64.deb":
      "f69659550d2dc64cfde0fd3ff51007ab746a6452fa1800ca7d0562e28002a1f7",
    "windows-amd64-setup.exe":
      "57f6db883e142d4e4e3190c6de274a5a3ba14498a2a943998ec5958353aa2317",
    "windows-arm64-setup.exe":
      "35f954bd909788b58f8650e78638c7e02e7288d4e207f42ff759fd58f5ee348c",
  },
  "0.3.5": {
    "linux-amd64.deb":
      "21cb770d515ca118ce896caf508018b9bf19047e71f1992dfc07dd46ec356de0",
    "linux-arm64.deb":
      "c552653536266bdd0267294d2276f2dca4d250ab66e96a6931f51acc090d191d",
    "windows-amd64-setup.exe":
      "ecd8c71320ca2cb36e4b0a37f7f16f2ba37497511dc1498b8b58db692d47b741",
    "windows-arm64-setup.exe":
      "01557ec0424b3e38ea1d5f820f4c68f0b8f10aa87df13765260a4c09fe0ed57e",
  },
  "0.3.4": {
    "linux-amd64.deb":
      "cbfd46146200c452b9f603ee417c8a25595413cbb18654d76cf6298deb3b11ea",
    "linux-arm64.deb":
      "9edad71d45da362a6e30ebf9735324a6f78949317b19c38033a26bacada47213",
    "windows-amd64-setup.exe":
      "29c39d2d92116fcfc229abe4d9c2f86284bb59a6f3f752f9010722207735a527",
    "windows-arm64-setup.exe":
      "1a30d3637707a82fa1b2deff0a36ee73a746b9103b1732be51e141ee54acffae",
  },
  "0.3.3": {
    "linux-amd64.deb":
      "e9f0e50b12b1eed59246fd976a3b1ccabc6a689a718e21b19dd16bf79473feeb",
    "linux-arm64.deb":
      "fc46f36b1ae248a8c1b3b0f8ab6cfe5e2a16cb8ccfd83d1a7a37aab895121d50",
    "windows-amd64-setup.exe":
      "1fb33ae51163eb56d6773ba4cabaa7da87161c2d76c52d8cb3aa85d44625f58a",
    "windows-arm64-setup.exe":
      "bc391cc98c0b795c3d24c48399708a1b4a936eb836d2b6ffb7b7ee40dc1e30d0",
  },
  "0.3.2": {
    "linux-amd64.deb":
      "ce6c124fe7db91c99270f31bd4519fcb09fa966cb5777655df2e745df619e77e",
    "linux-arm64.deb":
      "e0dc3de9c1cbd65325e6dc9c19f4674ea395cf77604c00a47cca8d40aa71671c",
    "windows-amd64-setup.exe":
      "4c9fce990f16c1c3fa90cec909558ae1aee4bc3f99ded74eb23451de9f25fd8e",
    "windows-arm64-setup.exe":
      "f741fd06233d6a816b95411157aa1c960a5f331392f9e1c4dd916f8d532d0146",
  },
  "0.3.1": {
    "linux-amd64.deb":
      "80ca61096743a4ee1f9f03681b601332d1e575f78b81b4023a566d546ff01d7e",
    "linux-arm64.deb":
      "b8d79ddef228c8304aa1d833e1fac035d23a5d2c7308366e2fde53d0144e3dfb",
    "windows-amd64-setup.exe":
      "a32a42b4c542fee38b887837ec63f7d560b83707e363cb14760fd84348921668",
    "windows-arm64-setup.exe":
      "ad27120ba997f8d592d46607e37a47ae73bd9760ad315ac90f5804e0a736b235",
  },
  "0.3.0": {
    "linux-amd64.deb":
      "fb04e84e979cedf1c5b9e9b544f8ed027cc7963d3b11a453b368e4f79209a448",
    "linux-arm64.deb":
      "f9717fb07278ce7ce973917dd03472fbc6f05ff3abb83e2df13ce0b3450ecef7",
    "windows-amd64-setup.exe":
      "7629d073f816cc555c177a9b68b2cc920c8683beacb17d3790b55bb52ee58f46",
    "windows-arm64-setup.exe":
      "fae13623946626089606a7c698ddfe5614a3fc5b94fb019f8adaec82ef27e52d",
  },
  "0.2.8": {
    "linux-amd64.deb":
      "25427e286b9c6a9474298f813988fcd0e6a775e8b35245962c25a9e0ce76a156",
    "linux-arm64.deb":
      "ca9827c70704c36c306eebabb9c9aa7ef0e0e03d89a5a432e1203aca44843e18",
    "windows-amd64-setup.exe":
      "b18840218e5f3eb0f5fc6119ee1ec5e312a40aadb05cdcd61f461204096cc889",
    "windows-arm64-setup.exe":
      "dda1586fe436d1f2df0481ad7d0c4e490067363e955701cff63b5aab82b4f350",
  },
  "0.2.7": {
    "linux-amd64.deb":
      "f8ce5242b29b1405c688ce660adf54548c2ee434367e771ce80a14dcd000b03e",
    "linux-arm64.deb":
      "9221892e3439511acdcc4889c09c1950d686d992cfb27f64e4af321d7e812b71",
    "windows-amd64-setup.exe":
      "99e1b4a2d214ed55919ea634d7e9561f167a0fb479ed6defaa022353755cea4f",
    "windows-arm64-setup.exe":
      "b2c9d30e50c1faf2d711b6b174f883b781ea94799ac9e279f1457fa739a54a53",
  },
  "0.2.6": {
    "linux-amd64.deb":
      "a5e6a47295b289e8682265ce27990181f5ca2be79cfd17086131435cad8a59cb",
    "linux-arm64.deb":
      "20fb7eae68ac080a8b0069e7021d0af75004d17b21ab702f12d3e7eebefcaa74",
    "windows-amd64-setup.exe":
      "20d88e042cf2d72544e99cba5e9a9deee37076b8aa1b8f71b8b9735fef8aab17",
    "windows-arm64-setup.exe":
      "1ed41910aa8f8181629567c230ab816d5dad5a84c2fa859414eb89e5bcd8df13",
  },
  "0.2.5": {
    "linux-amd64.deb":
      "ca762d36ec507e680f0a09a09a3bef360f0ba750380d3c083a0f96baa02663d2",
    "linux-arm64.deb":
      "2c71da9b8f8e5593a14237b706227a6c72add318630830c5e1e1555f5a5e52f8",
    "windows-amd64-setup.exe":
      "c770dee83a2a376df102dba8d614c8cf599d4d8533d70da6d96ab814e9f2637a",
    "windows-arm64-setup.exe":
      "7e7b1a4822bfeb14d0a90f500af21ad40756743ce0e5bdc24a258cd6cc9d0c78",
  },
  "0.2.4": {
    "linux-amd64.deb":
      "1cef8fa51d444bc1307eb17cd2dddc5af1fbdd88fb188af55a53f0e93968ba1b",
    "linux-arm64.deb":
      "2727ab33a1e867316f6dae107f4277952739946adbe94e2f8890adb06699f03f",
    "windows-amd64-setup.exe":
      "0354f3394f5e6ff4b40d0cbb97423e77f8f4bd48631fa05b7131d58a45ce15a2",
    "windows-arm64-setup.exe":
      "0bc90bae196ad7c659d011d82c962d64db82c72d061702db4228e04bbb4617dc",
  },
  "0.2.3": {
    "windows-amd64-setup.exe":
      "3ccea9be94a69f3b48897ff192ca2d99f9ad13db31b9c6b0c8d55257b4e49d08",
    "windows-arm64-setup.exe":
      "6a80deb51b04266e4b4f288b64eed6a898a29bdbdd80124f3f31502140f66c1e",
    "linux-amd64.deb":
      "4bfa55aeecc36a2bbf50c2d25e0000963fd1502bb4b9bd25365a994e4bf65032",
    "linux-arm64.deb":
      "5b00aed269cfcfa55151dad5b4ae509b521d598785a72dbd81c5783288924441",
  },
  "0.2.2": {
    "windows-amd64-setup.exe":
      "0bea0005e899f0e44c4f64da929fddf1c487f0b805c5450061babbc529d7931a",
    "windows-arm64-setup.exe":
      "97d2fc45d2d40d9891fc972221d3305200cbf017128af8c267a320116a6943d3",
    "linux-amd64.deb":
      "a01e135dfe1205246c4aa5fda0539d6bc1c515795cea85152199df6829b28d84",
    "linux-arm64.deb":
      "6b71f160ee1a919184c6b587b3e8314684786c3c7dd9bc528dd0dac0f84727b2",
  },
  "0.2.1": {
    "windows-amd64-setup.exe":
      "02225db115aa5dc833ed39456517af25e7515f262fb5a46140483191a4c67043",
    "windows-arm64-setup.exe":
      "d3f6df41499d2d467f233ea3c7a04d6eb9c6db1e5baba352ba317e32fcfaf1a5",
    "linux-amd64.deb":
      "57c8f71f5b79fc56fe86a8ab0f750b7cf68073c864f5f12b371912e8472e8aa9",
    "linux-arm64.deb":
      "b6cc7f4813ad52ba50451580b2cda62a6133809d9125063ba58f7d9ed25e5937",
  },
  "0.2.0": {
    "windows-amd64-setup.exe":
      "734083744f8a84658168d77ffb39ddb2e87e63863e943065898060f43e830f12",
    "windows-arm64-setup.exe":
      "af23f4749b53627c58ebbc132462fc6b01af3cd3155dd0376fa480224082a8f1",
    "linux-amd64.deb":
      "aeca4d8d293a34b4e0839de88604eeb91743a1349e18ad9931f088462fd61310",
    "linux-arm64.deb":
      "90414de3673eedf6f6a350f7ea14db04bc989138ad2a539873f7ff0a7992139f",
  },
  "0.1.1": {
    "windows-amd64-setup.exe":
      "8eba4dd463aae4ba3496e6db49ea5a2e3545d216d87cb2293f72be6e1f05cae0",
    "windows-arm64-setup.exe":
      "3feb4b6bb6e264cfbc411ed50c7677de23a3aec8244ebb5a88e378613cabc36e",
    "linux-amd64.deb":
      "545481b84ba6996909c9559809e0dcd22f14964c1e5e9d301a1945c4b1291901",
    "linux-arm64.deb":
      "eeeefddf60d718fdab47268323f566641f099614d173a474847019fddb44d547",
  },
  "0.1.0": {
    "windows-amd64-setup.exe":
      "ce16d3773dab00538034c8c4a54006ad2d52408fb09c3f4e8d9396de4f44908e",
    "windows-arm64-setup.exe":
      "52c9866e5802b87b4123dcaa90495df36a260ba8c90c5468c99ed7a64e251979",
    "linux-amd64.deb":
      "f5e0c33f781c3c18151dc62a492b2f05ca96b38ee5419d5615209f4928f9d54c",
    "linux-arm64.deb":
      "b0efbb88c46c9993a98afa97c9abe200f5908d2bd1d351a21489be60e239f2c5",
  },
  "0.0.2": {
    "windows-amd64-setup.exe":
      "29141eaee3644fa792c84cbad7431f8984340406398c0375f5ca181aee1650ce",
    "windows-arm64-setup.exe":
      "089b4cada612209e1fc07ceda1d6c3a927f61965b2bb7f4f6daad142c5fd7d31",
    "linux-amd64.deb":
      "04366dcc82d9379f80359662ae8530c889e9f8d5df8f361b55d0c38503f36826",
    "linux-arm64.deb":
      "203010ff71cfc34e2c923454259fe30c5ec40da47bbdb2e290c1c259956773dd",
  },
};
const [target, version = "0.0.2"] = process.argv.slice(2);
if (!Object.hasOwn(baselines, version)) throw Error("Unknown upgrade version");
const hashes = baselines[version];
if (!Object.hasOwn(hashes, target)) throw Error("Unknown upgrade baseline");
const name = "DeziroSlides-" + version + "-" + target;
const path = join(".tmp", "upgrade", name);
mkdirSync(".tmp/upgrade", { recursive: true });
if (!existsSync(path))
  execFileSync(
    process.platform === "win32" ? "curl.exe" : "curl",
    [
      "--fail",
      "--location",
      "--silent",
      "--show-error",
      "--retry",
      "3",
      "--max-time",
      "120",
      "--output",
      path,
      "https://github.com/qiyuanhuakai/deziroslides/releases/download/v" +
        version +
        "/" +
        name,
    ],
    { stdio: "inherit", windowsHide: true },
  );
if (
  createHash("sha256").update(readFileSync(path)).digest("hex") !==
  hashes[target]
)
  throw Error("Wrong SHA-256 for " + name);
console.log("Verified " + name);
