// Copyright (c) 2026 Oboo Cheng
// SPDX-License-Identifier: GPL-3.0-only

import Darwin
import Foundation
import Network
import NetworkExtension
import Tunnel
import os

let groupID = "group.com.willingforce.bowel"

final class PacketTunnelProvider: NEPacketTunnelProvider {
    private var sampler: DispatchSourceTimer?
    private var pressure: DispatchSourceMemoryPressure?
    private var paths: NWPathMonitor?
    /// What follows belongs to this queue.
    private let queue = DispatchQueue(label: "com.willingforce.bowel.tunnel.state", qos: .utility)
    private var peak: UInt64 = 0
    private var ticks = 0
    private var freedAt = Date.distantPast
    private var network: String?
    private var pendingReset: DispatchWorkItem?
    private var sleptAt: Date?
    private let log = OSLog(subsystem: "com.willingforce.bowel.tunnel", category: "tunnel")

    /// The core's folder in the App Group: the app's data folder there
    /// (app_ios.go), where its core manager writes config.yaml and keeps the
    /// providers and rule sets the config names.
    private var dir: URL {
        let d = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: groupID)!.appendingPathComponent("core")
        try? FileManager.default.createDirectory(at: d, withIntermediateDirectories: true)
        return d
    }

    override func startTunnel(options: [String: NSObject]?, completionHandler: @escaping (Error?) -> Void) {
        startSampler()
        watchMemoryPressure()
        let s = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: "127.0.0.1")
        let v4 = NEIPv4Settings(addresses: ["198.18.0.1"], subnetMasks: ["255.255.255.252"])
        v4.includedRoutes = [NEIPv4Route.default()]
        s.ipv4Settings = v4
        // IPv6 always comes in too, or it would go out beside the VPN; where
        // the network has none the core refuses it and apps use IPv4. The
        // address is the one internal/core/config.go gives the core.
        let v6 = NEIPv6Settings(addresses: ["fdfe:dcba:9876::1"], networkPrefixLengths: [126])
        v6.includedRoutes = [NEIPv6Route.default()]
        s.ipv6Settings = v6
        s.dnsSettings = NEDNSSettings(servers: ["198.18.0.2"])
        s.mtu = 1500
        setTunnelNetworkSettings(s) { [weak self] error in
            guard let self else { return }
            if let error { self.failed("settings", error); completionHandler(error); return }
            guard let fd = Self.tunnelFD() else {
                self.failed("utun", nil)
                completionHandler(NSError(domain: "bowel", code: 1, userInfo: [NSLocalizedDescriptionKey: "找不到 utun 文件描述符"]))
                return
            }
            let path = self.dir.path
            let limit = Self.limitMB()
            DispatchQueue.global(qos: .userInitiated).async {
                var err: NSError?
                // Leave room for what isn't Go heap: stacks, the binary's own pages.
                TunnelStart(path, fd, max(limit - 12, 20), &err)
                if let err { self.failed("core", err) } else {
                    self.queue.async { self.sample(note: "started") }
                    self.watchNetwork()
                }
                completionHandler(err)
            }
        }
    }

    /// Keeps why the tunnel did not start: the app only hears from the system
    /// that an internal error occurred.
    private func failed(_ step: String, _ error: Error?) {
        let why = error.map { "\($0 as NSError)" } ?? "none found"
        os_log("start failed: %{public}@: %{public}@", log: log, type: .error, step, why)
        queue.sync { self.sample(note: "failed: \(step): \(why)") }
    }

    override func stopTunnel(with reason: NEProviderStopReason, completionHandler: @escaping () -> Void) {
        os_log("stop reason %d", log: log, Int(reason.rawValue))
        paths?.cancel()
        queue.async {
            self.pendingReset?.cancel()
            self.sample(note: "stop:\(reason.rawValue)")
        }
        DispatchQueue.global().async {
            TunnelStop()
            completionHandler()
        }
    }

    override func sleep(completionHandler: @escaping () -> Void) {
        queue.async {
            self.sleptAt = Date()
            self.freeMemory(note: "sleep")
            completionHandler()
        }
    }

    override func wake() {
        queue.async {
            guard let slept = self.sleptAt else { return }
            self.sleptAt = nil
            // The device wakes for every notification: only a sleep long
            // enough for servers and NATs to give up on us counts.
            if Date().timeIntervalSince(slept) >= 60 { TunnelWoke() }
        }
    }

    /// Watches the network under the tunnel. One that changed has the core
    /// drop the old one's connections (tunnel.NetworkChanged).
    private func watchNetwork() {
        let m = NWPathMonitor()
        m.pathUpdateHandler = { [weak self] in self?.pathChanged($0) }
        m.start(queue: queue)
        paths = m
    }

    private func pathChanged(_ path: Network.NWPath) {
        pendingReset?.cancel()
        pendingReset = nil
        // No network: whether it is another one shows when one is back.
        guard path.status != .unsatisfied, let now = Self.identity(of: path) else { return }
        guard let was = network else { network = now; return }
        guard now != was else { return }
        // A handover reports several paths in a row; the last one counts.
        let reset = DispatchWorkItem { [weak self] in
            guard let self else { return }
            self.network = now
            os_log("network changed", log: self.log)
            TunnelNetworkChanged()
            self.sample(note: "network: \(was) -> \(now)")
        }
        pendingReset = reset
        queue.asyncAfter(deadline: .now() + 0.5, execute: reset)
    }

    /// The network a path is on: the interface traffic leaves by and its IPv4
    /// router, which tells one Wi-Fi from the next. IPv6's comes late and
    /// changes on the same network. nil while there is only the tunnel itself.
    private static func identity(of path: Network.NWPath) -> String? {
        let physical: [NWInterface.InterfaceType] = [.wifi, .cellular, .wiredEthernet]
        guard let i = path.availableInterfaces.first(where: { physical.contains($0.type) }) else { return nil }
        let routers = path.gateways.compactMap { g -> String? in
            if case let .hostPort(.ipv4(a), _) = g { return "\(a)" }
            return nil
        }
        return ([i.name] + (i.type == .cellular ? [] : routers.sorted())).joined(separator: " ")
    }

    private func watchMemoryPressure() {
        let p = DispatchSource.makeMemoryPressureSource(eventMask: [.warning, .critical], queue: queue)
        p.setEventHandler { [weak self] in self?.freeMemory(note: "pressure") }
        p.resume()
        pressure = p
    }

    /// Gives the system back what the Go runtime holds and doesn't use.
    private func freeMemory(note: String) {
        freedAt = Date()
        TunnelFreeMemory()
        sample(note: note)
    }

    /// The kernel-control socket of the utun the system opened for us.
    static func tunnelFD() -> Int32? {
        var name = [CChar](repeating: 0, count: Int(IFNAMSIZ))
        for fd in Int32(0)...1024 {
            var len = socklen_t(name.count)
            if getsockopt(fd, 2 /* SYSPROTO_CONTROL */, 2 /* UTUN_OPT_IFNAME */, &name, &len) == 0, String(cString: name).hasPrefix("utun") {
                return fd
            }
        }
        return nil
    }

    static func footprint() -> UInt64 {
        var info = task_vm_info_data_t()
        var count = mach_msg_type_number_t(MemoryLayout<task_vm_info_data_t>.size / MemoryLayout<natural_t>.size)
        let r = withUnsafeMutablePointer(to: &info) {
            $0.withMemoryRebound(to: integer_t.self, capacity: Int(count)) { task_info(mach_task_self_, task_flavor_t(TASK_VM_INFO), $0, &count) }
        }
        return r == KERN_SUCCESS ? info.phys_footprint : 0
    }

    /// The real limit of this process: what it uses plus what it may still use.
    static func limitMB() -> Int32 {
        Int32((footprint() + UInt64(os_proc_available_memory())) / 1_048_576)
    }

    /// The memory log, for measuring on a device: a line every sampleEvery
    /// seconds and one for each event. It is in the group's caches, where
    /// `devicectl device copy from` may read it.
    private let memLog: URL = {
        let d = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: groupID)!.appendingPathComponent("Library/Caches")
        try? FileManager.default.createDirectory(at: d, withIntermediateDirectories: true)
        return d.appendingPathComponent("tunnel-mem.jsonl")
    }()
    private static let sampleEvery = 10
    private static let memLogLimit: UInt64 = 2 << 20
    /// iOS ends the extension at its limit without a warning: with less than
    /// this left, what Go holds goes back, at most every ten seconds.
    private static let lowMemory = 8 << 20

    private func startSampler() {
        try? FileManager.default.removeItem(at: memLog)
        FileManager.default.createFile(atPath: memLog.path, contents: nil)
        let t = DispatchSource.makeTimerSource(queue: queue)
        t.schedule(deadline: .now(), repeating: 1, leeway: .milliseconds(200))
        t.setEventHandler { [weak self] in
            guard let self else { return }
            self.peak = max(self.peak, Self.footprint())
            if os_proc_available_memory() < Self.lowMemory, Date().timeIntervalSince(self.freedAt) >= 10 {
                self.freeMemory(note: "low")
            }
            // Each second at first, when it takes the most.
            if self.ticks < 30 || self.ticks % Self.sampleEvery == 0 { self.sample(note: nil) }
            self.ticks += 1
        }
        t.resume()
        sampler = t
    }

    /// On the queue.
    private func sample(note: String?) {
        let f = Self.footprint(), mb = { (b: UInt64) in Double(b) / 1_048_576 }
        peak = max(peak, f)
        var row: [String: Any] = ["t": Date().timeIntervalSince1970, "footprintMB": mb(f), "peakMB": mb(peak), "limitMB": Self.limitMB(), "go": TunnelGoStats()]
        if let note { row["note"] = note }
        guard let data = try? JSONSerialization.data(withJSONObject: row), let h = try? FileHandle(forWritingTo: memLog) else { return }
        if let end = try? h.seekToEnd(), end > Self.memLogLimit { try? h.truncate(atOffset: 0) }
        try? h.write(contentsOf: data + Data([10]))
        try? h.close()
    }
}
