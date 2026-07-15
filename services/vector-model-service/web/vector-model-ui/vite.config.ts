import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { resolve } from 'path';

export default defineConfig({
  plugins: [react()],
  base: '/apps/vector-model-ui/',
  build: {
    lib: {
      entry: resolve(__dirname, 'src/index.tsx'),
      name: 'VectorModelUI',
      formats: ['iife'],
      fileName: 'vector-model-ui',
    },
    outDir: 'dist',
    emptyOutDir: true,
  },
});
