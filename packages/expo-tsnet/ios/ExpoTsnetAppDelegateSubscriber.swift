import ExpoModulesCore
import TsnetCore
import UIKit

public class ExpoTsnetAppDelegateSubscriber: ExpoAppDelegateSubscriber {
  public func application(
    _ application: UIApplication,
    willFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil
  ) -> Bool {
    FetchRouting.install()
    return true
  }
}
