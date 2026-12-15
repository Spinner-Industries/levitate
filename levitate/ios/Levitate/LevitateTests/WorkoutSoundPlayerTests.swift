import XCTest
import AVFoundation
@testable import Levitate

/// A timer's end sound plays even after iOS has stopped the audio engine
/// (an interruption or a route change), and a sound that cannot play leaves
/// a line in the diagnostics log.
@MainActor
final class WorkoutSoundPlayerTests: XCTestCase {
    private struct StartFailure: Error {}

    @MainActor
    private final class FakeOutput: WorkoutSoundOutput {
        var isEngineRunning = false
        var isNodePlaying = false
        var activateError: Error?
        var startError: Error?
        var calls: [String] = []
        var scheduled: [AVAudioPCMBuffer] = []

        func activateSession() throws {
            calls.append("activate")
            if let activateError { throw activateError }
        }

        func startEngine() throws {
            calls.append("start")
            if let startError { throw startError }
            isEngineRunning = true
        }

        func restartNode() {
            calls.append("restartNode")
            isNodePlaying = true
        }

        func schedule(_ buffer: AVAudioPCMBuffer) {
            calls.append("schedule")
            scheduled.append(buffer)
        }
    }

    private let directory = FileManager.default.temporaryDirectory
        .appendingPathComponent("sound-\(UUID().uuidString)")

    private func makeLog() -> DiagnosticsLog {
        addTeardownBlock { [directory] in try? FileManager.default.removeItem(at: directory) }
        return DiagnosticsLog(fileURL: directory.appendingPathComponent("log.json"))
    }

    // MARK: - Starting

    func testFirstSoundActivatesTheSessionAndStartsTheEngine() {
        let output = FakeOutput()
        let player = WorkoutSoundPlayer(output: output, log: makeLog())

        player.playRestComplete()

        XCTAssertEqual(output.calls, ["activate", "start", "restartNode", "schedule"])
    }

    func testRunningEngineJustSchedules() {
        let output = FakeOutput()
        output.isEngineRunning = true
        output.isNodePlaying = true
        let player = WorkoutSoundPlayer(output: output, log: makeLog())

        player.playCountdownTick()

        XCTAssertEqual(output.calls, ["schedule"])
    }

    func testStoppedNodeOnARunningEngineIsRestarted() {
        let output = FakeOutput()
        output.isEngineRunning = true
        let player = WorkoutSoundPlayer(output: output, log: makeLog())

        player.playCountdownTick()

        XCTAssertEqual(output.calls, ["restartNode", "schedule"])
    }

    // MARK: - After iOS stops the engine

    /// The reported bug: the engine stopped (interruption or route change)
    /// while the node still said it was playing, so the end sound was queued
    /// on a node that would never play it.
    func testEngineStoppedBehindTheNodesBackIsRestartedWithTheNode() {
        let output = FakeOutput()
        let player = WorkoutSoundPlayer(output: output, log: makeLog())
        player.playCountdownTick()

        output.isEngineRunning = false
        output.calls = []
        player.playRestComplete()

        XCTAssertTrue(output.isNodePlaying)
        XCTAssertEqual(output.calls, ["activate", "start", "restartNode", "schedule"])
    }

    // MARK: - Failures

    func testEngineThatWillNotStartIsLoggedAndNothingIsScheduled() throws {
        let output = FakeOutput()
        output.startError = NSError(domain: NSOSStatusErrorDomain, code: 561_015_905)
        let log = makeLog()
        let player = WorkoutSoundPlayer(output: output, log: log)

        player.playRestComplete()

        XCTAssertTrue(output.scheduled.isEmpty)
        let entry = try XCTUnwrap(log.entries.last)
        XCTAssertEqual(entry.kind, .audio)
        XCTAssertEqual(entry.operation, "workout_sound.start")
        XCTAssertEqual(entry.error, "\(NSOSStatusErrorDomain)_561015905")
    }

    func testSessionThatWillNotActivateIsLoggedAndTheEngineIsLeftAlone() throws {
        let output = FakeOutput()
        output.activateError = NSError(domain: NSOSStatusErrorDomain, code: 560_557_684)
        let log = makeLog()
        let player = WorkoutSoundPlayer(output: output, log: log)

        player.playRestComplete()

        XCTAssertEqual(output.calls, ["activate"])
        XCTAssertEqual(try XCTUnwrap(log.entries.last).error, "\(NSOSStatusErrorDomain)_560557684")
    }

    func testNextSoundRetriesAfterAFailedStart() {
        let output = FakeOutput()
        output.startError = StartFailure()
        let player = WorkoutSoundPlayer(output: output, log: makeLog())
        player.playRestComplete()

        output.startError = nil
        output.calls = []
        player.playRestComplete()

        XCTAssertEqual(output.calls, ["activate", "start", "restartNode", "schedule"])
    }

    // MARK: - Cues

    func testEachCueSchedulesOneBufferOfItsLength() {
        let output = FakeOutput()
        let player = WorkoutSoundPlayer(output: output, log: makeLog())

        player.playCountdownTick()
        player.playRestComplete()
        player.playNewExerciseChime()

        XCTAssertEqual(output.scheduled.map(\.frameLength), [
            AVAudioFrameCount(44100 * 0.08),
            AVAudioFrameCount(44100 * 0.6),
            AVAudioFrameCount(44100 * 0.5),
        ])
    }
}
