import {defineConfig} from 'vite';
import react from '@vitejs/plugin-react';

// The existing MapLibre React component runs unchanged in a static build.
// Go serves this build and the API from the same origin.
export default defineConfig({
 plugins:[react()],
 build:{outDir:'web-dist',emptyOutDir:true},
 server:{host:'127.0.0.1',proxy:{'/api':'http://127.0.0.1:8080'}},
});
