import baseConfig from '../../eslint.config.mjs';

export default [
  ...baseConfig,
  { ignores: ['.expo', 'ios', 'android', '**/out-tsc'] },
];
