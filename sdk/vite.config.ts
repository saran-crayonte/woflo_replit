import { defineConfig } from 'vite';
import dts from 'vite-plugin-dts';
import { resolve } from 'path';

export default defineConfig({
  build: {
    lib: {
      // Entry point for the library
      entry: resolve(__dirname, 'src/index.ts'),
      name: 'WofloSDK',
      fileName: (format) => {
        if (format === 'es') {
          return 'woflo-sdk.js';
        }
        if (format === 'umd') {
          return 'woflo-sdk.umd.cjs';
        }
        return `woflo-sdk.${format}.js`;
      },
      formats: ['es', 'umd'],
    },
    rollupOptions: {
      // Externalize dependencies that shouldn't be bundled
      external: ['axios', 'jwt-decode'],
      output: {
        // Global variables to use in the UMD build for externalized deps
        globals: {
          axios: 'axios',
          'jwt-decode': 'jwtDecode',
        },
      },
    },
    sourcemap: true,
    minify: 'esbuild',
    reportCompressedSize: true,
    // Ensure we generate proper ESM output
    target: 'es2020',
  },
  plugins: [
    dts({
      insertTypesEntry: true,
      tsconfigPath: './tsconfig.json',
      // Ensure all types are included
      include: ['src/**/*'],
    }),
  ],
  resolve: {
    alias: {
      '@': resolve(__dirname, 'src'),
    },
  },
  // For testing with Vitest
  test: {
    globals: true,
    environment: 'jsdom',
    setupFiles: ['./test/setup.ts'],
  },
  // Ensure Vite handles TypeScript properly
  esbuild: {
    target: 'es2020',
  },
});
