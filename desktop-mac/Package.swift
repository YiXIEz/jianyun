// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "JianyunMac",
    platforms: [
        .macOS(.v13)
    ],
    products: [
        .executable(name: "JianyunMac", targets: ["JianyunMac"])
    ],
    targets: [
        .executableTarget(
            name: "JianyunMac",
            path: "Sources/JianyunMac",
            linkerSettings: [
                .linkedFramework("AppKit"),
                .linkedFramework("WebKit"),
                .linkedFramework("Carbon"),
                .linkedFramework("ApplicationServices")
            ]
        )
    ]
)
