import Foundation
import React
import TsnetCore

/// Sends `fetch` and `XMLHttpRequest` through the proxy.
enum FetchRouting {
  /// React Native and Expo each create one URLSession, on their first request, and keep it. So this
  /// has to run before JS does, whether or not the app has started the node by then.
  @MainActor
  static func install() {
    guard #available(iOS 17.0, *), isEnabled else {
      return
    }
    let provider: @convention(block) () -> URLSessionConfiguration? = { makeConfiguration() }
    RCTSetCustomNSURLSessionConfigurationProvider { makeConfiguration() }

    // Expo replaces React Native's `fetch` with its own. Its hook is looked up by name because the
    // expo package isn't something a SwiftPM module can depend on.
    let selector = NSSelectorFromString("setCustomURLSessionConfigurationProvider:")
    for name in ["EXFetchCustomExtension", "ExpoFetchCustomExtension"] {
      if let hook = NSClassFromString(name) as? NSObject.Type, hook.responds(to: selector) {
        hook.perform(selector, with: provider)
        return
      }
    }
    TsnetcoreLog("app: couldn't find Expo's fetch, so it won't reach the tailnet")
  }

  /// Set by the config plugin's `routeFetch` option.
  private static var isEnabled: Bool {
    Bundle.main.object(forInfoDictionaryKey: "ExpoTsnetRouteFetch") as? Bool ?? true
  }

  @available(iOS 17.0, *)
  private static func makeConfiguration() -> URLSessionConfiguration {
    // The same settings React Native and Expo use themselves.
    let configuration = URLSessionConfiguration.default
    configuration.httpShouldSetCookies = true
    configuration.httpCookieAcceptPolicy = .always
    configuration.httpCookieStorage = .shared
    if Bundle.main.object(forInfoDictionaryKey: "ReactNetworkForceWifiOnly") as? Bool == true {
      configuration.allowsCellularAccess = false
    }
    do {
      configuration.proxyConfigurations = [try TsnetProxy.configuration()]
    } catch {
      TsnetcoreLog("app: couldn't start the proxy, so fetch won't reach the tailnet: \(error.localizedDescription)")
    }
    return configuration
  }
}
