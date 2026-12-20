const {
  AndroidConfig,
  withAndroidManifest,
  withInfoPlist,
} = require('expo/config-plugins');

/**
 * @typedef {object} Options
 * @property {boolean} [routeFetch] Whether `fetch` and `XMLHttpRequest` go through the tailnet node.
 *   Defaults to true. It's fixed at build time because both platforms set up their HTTP clients
 *   before JS runs.
 */

/** @type {import('expo/config-plugins').ConfigPlugin<Options | void>} */
module.exports = function withTsnet(config, options) {
  const routeFetch = options?.routeFetch ?? true;

  config = withInfoPlist(config, (mod) => {
    mod.modResults.ExpoTsnetRouteFetch = routeFetch;
    return mod;
  });

  return withAndroidManifest(config, (mod) => {
    AndroidConfig.Manifest.addMetaDataItemToMainApplication(
      AndroidConfig.Manifest.getMainApplicationOrThrow(mod.modResults),
      'dev.wuguishifu.tsnet.ROUTE_FETCH',
      String(routeFetch),
    );
    return mod;
  });
};
