import ExpoModulesCore
import Foundation
import TsnetCore

public class ExpoTsnetModule: Module {
  private let statusListener = StatusListener()

  public func definition() -> ModuleDefinition {
    Name("ExpoTsnet")

    Events("onStatusChange")

    OnCreate {
      statusListener.onStatus = { [weak self] status in
        self?.sendEvent("onStatusChange", ["status": status])
      }
      // Never cleared: after a JS reload the next module replaces it, and may already have by the time
      // this one is destroyed.
      TsnetcoreSetStatusListener(statusListener)
    }

    OnAppEntersForeground {
      DispatchQueue.global(qos: .userInitiated).async {
        TsnetcoreResume()
      }
    }

    AsyncFunction("start") { (options: [String: Any]) in
      var config = options
      config["dir"] = try stateDirectory().path
      if config["hostname"] == nil {
        config["hostname"] = appName()
      }
      let json = try JSONSerialization.data(withJSONObject: config)
      try check { TsnetcoreStart(String(decoding: json, as: UTF8.self), $0) }
    }

    AsyncFunction("stop") {
      TsnetcoreStop()
    }

    AsyncFunction("login") {
      try check { TsnetcoreLogin($0) }
    }

    AsyncFunction("logout") {
      try check { TsnetcoreLogout($0) }
    }

    AsyncFunction("getPeers") { () -> String in
      var peers = ""
      try check { peers = TsnetcorePeers($0) }
      return peers
    }

    Function("getStatus") {
      TsnetcoreStatus()
    }

    Function("getLogs") {
      TsnetcoreLogs()
    }
  }

  /// The node's keys identify this device, so they stay out of backups: restored onto another phone,
  /// they'd make two devices claim to be the same one.
  private func stateDirectory() throws -> URL {
    var directory = try FileManager.default
      .url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
      .appendingPathComponent("expo-tsnet", isDirectory: true)
    try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
    var values = URLResourceValues()
    values.isExcludedFromBackup = true
    try directory.setResourceValues(values)
    return directory
  }

  private func appName() -> String {
    let info = Bundle.main.infoDictionary
    return info?["CFBundleDisplayName"] as? String ?? info?["CFBundleName"] as? String ?? "expo-tsnet"
  }
}

private final class StatusListener: NSObject, TsnetcoreStatusListenerProtocol {
  var onStatus: ((String) -> Void)?

  func onStatus(_ status: String?) {
    if let status {
      onStatus?(status)
    }
  }
}

/// Runs a Go function that reports failure through an error pointer.
private func check(_ body: (NSErrorPointer) -> Void) throws {
  var error: NSError?
  body(&error)
  if let error {
    throw TsnetException(error.localizedDescription)
  }
}

private final class TsnetException: GenericException<String> {
  override var code: String { "ERR_TSNET" }
  override var reason: String { param }
}
