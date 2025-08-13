/// <reference types="vite/client" />

// Fix for Vite's import.meta.env type
declare namespace NodeJS {
  interface ProcessEnv {
    NODE_ENV: 'development' | 'production' | 'test';
  }
}

// Fix for Vite's import.meta.env type
interface ImportMetaEnv {
  readonly VITE_APP_TITLE?: string;
  // Add other environment variables you want to support here
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}

// Add global type declarations if needed
declare module '*.vue' {
  import { DefineComponent } from 'vue';
  const component: DefineComponent<{}, {}, any>;
  export default component;
}
