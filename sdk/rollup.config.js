import commonjs from '@rollup/plugin-commonjs';
import { nodeResolve } from '@rollup/plugin-node-resolve';
import babel from '@rollup/plugin-babel';
import { terser } from 'rollup-plugin-terser';
import json from '@rollup/plugin-json';
import typescript from 'rollup-plugin-typescript2';

const pkg = require('./package.json');

const extensions = ['.js', '.jsx', '.ts', '.tsx'];

const basePlugins = [
  nodeResolve({ extensions }),
  commonjs({
    include: /node_modules/,
    requireReturnsDefault: 'auto',
  }),
  json(),
  typescript({
    typescript: require('typescript'),
    tsconfig: './tsconfig.json',
    useTsconfigDeclarationDir: true,
  }),
  babel({
    babelHelpers: 'bundled',
    exclude: 'node_modules/**',
    extensions,
  }),
];

const devPlugins = [];
const prodPlugins = [
  terser({
    compress: {
      pure_getters: true,
      unsafe: true,
      unsafe_comps: true,
    },
  }),
];

const config = (env) => {
  const isProd = env === 'production';
  const plugins = [...basePlugins, ...(isProd ? prodPlugins : devPlugins)];

  return [
    // Browser-friendly UMD build
    {
      input: 'src/index.ts',
      output: {
        name: 'WofloSDK',
        file: pkg.browser,
        format: 'umd',
        sourcemap: true,
        globals: {
          axios: 'axios',
          'jwt-decode': 'jwtDecode',
        },
      },
      plugins,
      external: ['axios', 'jwt-decode'],
    },
    // ES module build
    {
      input: 'src/index.ts',
      output: [
        {
          file: pkg.module,
          format: 'esm',
          sourcemap: true,
        },
      ],
      plugins,
      external: ['axios', 'jwt-decode'],
    },
  ];
};

export default config(process.env.NODE_ENV);
