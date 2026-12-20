import {createRoot} from 'react-dom/client'
import {Editor} from './editor/editor'
import {native} from './overlay/native'
const mode=new URLSearchParams(location.search).get('mode')
if(mode==='audience'||mode==='speaker')native(mode==='speaker')
else createRoot(document.getElementById('app')!).render(<Editor/>)
