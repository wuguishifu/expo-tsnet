import Foundation
import Network
import TsnetCore

/// The localhost proxy in front of the embedded node, for native code that needs the tailnet.
/// `fetch` already goes through it.
@available(iOS 17.0, *)
public enum TsnetProxy {
  /// Starts the proxy if it isn't running, and returns how to connect to it. The result stays valid
  /// for the life of the process.
  public static func configuration() throws -> ProxyConfiguration {
    var error: NSError?
    TsnetcoreStartProxy(&error)
    if let error {
      throw error
    }
    let port = NWEndpoint.Port(integerLiteral: UInt16(TsnetcoreProxyPort()))
    var configuration = ProxyConfiguration(httpCONNECTProxy: .hostPort(host: "127.0.0.1", port: port))
    configuration.applyCredential(username: TsnetcoreProxyUsername(), password: TsnetcoreProxyPassword())
    // Servers on the device itself, such as Metro in a simulator.
    configuration.excludedDomains = ["localhost", "127.0.0.1"]
    return configuration
  }
}
