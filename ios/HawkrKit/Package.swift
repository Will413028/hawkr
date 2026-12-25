// swift-tools-version: 6.0
import PackageDescription

let package = Package(
  name: "HawkrKit",
  platforms: [.iOS("26.0"), .macOS("26.0")],
  products: [
    .library(name: "HawkrKit", targets: ["HawkrKit"]),
    .library(name: "HawkrDesign", targets: ["HawkrDesign"]),
  ],
  dependencies: [
    .package(url: "https://github.com/connectrpc/connect-swift.git", exact: "1.2.3"),
    .package(url: "https://github.com/apple/swift-protobuf.git", exact: "1.43.0"),
    .package(url: "https://github.com/kean/Nuke.git", exact: "13.2.3"),
  ],
  targets: [
    .target(
      name: "HawkrAPI",
      dependencies: [
        .product(name: "Connect", package: "connect-swift"),
        .product(name: "SwiftProtobuf", package: "swift-protobuf"),
      ]
    ),
    .target(
      name: "HawkrUIText",
      dependencies: [
        "HawkrAPI",
        .product(name: "Connect", package: "connect-swift"),
        .product(name: "SwiftProtobuf", package: "swift-protobuf"),
      ]
    ),
    .target(
      name: "HawkrKit",
      dependencies: [
        "HawkrAPI",
        "HawkrUIText",
        .product(name: "Connect", package: "connect-swift"),
        .product(name: "SwiftProtobuf", package: "swift-protobuf"),
        .product(name: "Nuke", package: "Nuke"),
        .product(name: "NukeUI", package: "Nuke"),
      ]
    ),
    .target(
      name: "HawkrDesign",
      dependencies: ["HawkrKit"]
    ),
    .testTarget(
      name: "HawkrKitTests",
      dependencies: [
        "HawkrKit",
        "HawkrAPI",
        .product(name: "Connect", package: "connect-swift"),
        .product(name: "SwiftProtobuf", package: "swift-protobuf"),
        .product(name: "Nuke", package: "Nuke"),
      ]
    ),
    .testTarget(
      name: "HawkrUITextTests",
      dependencies: [
        "HawkrUIText",
        "HawkrAPI",
        .product(name: "Connect", package: "connect-swift"),
      ],
      resources: [.copy("gen/golden.gen.json")]
    ),
    .testTarget(
      name: "HawkrDesignTests",
      dependencies: [
        "HawkrDesign",
        "HawkrKit",
        "HawkrAPI",
      ]
    ),
  ],
  swiftLanguageModes: [.v6]
)
