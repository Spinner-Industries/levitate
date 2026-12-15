import AVFoundation

/// The audio engine and player node the sound player drives. A protocol so
/// tests can stand in for them.
protocol WorkoutSoundOutput: AnyObject {
    var isEngineRunning: Bool { get }
    var isNodePlaying: Bool { get }
    func activateSession() throws
    func startEngine() throws
    /// Stops and replays the player node. After iOS stops the engine (an
    /// interruption or a route change) the node can still report playing
    /// while it plays nothing.
    func restartNode()
    func schedule(_ buffer: AVAudioPCMBuffer)
}

/// The engine and node on the shared playback session.
final class EngineSoundOutput: WorkoutSoundOutput {
    private let engine = AVAudioEngine()
    private let playerNode = AVAudioPlayerNode()

    init(sampleRate: Double) {
        engine.attach(playerNode)
        let format = AVAudioFormat(standardFormatWithSampleRate: sampleRate, channels: 1)!
        engine.connect(playerNode, to: engine.mainMixerNode, format: format)
    }

    var isEngineRunning: Bool { engine.isRunning }
    var isNodePlaying: Bool { playerNode.isPlaying }

    func activateSession() throws {
        try AVAudioSession.sharedInstance().setCategory(.playback, options: .mixWithOthers)
        try AVAudioSession.sharedInstance().setActive(true)
    }

    func startEngine() throws {
        try engine.start()
    }

    func restartNode() {
        playerNode.stop()
        playerNode.play()
    }

    func schedule(_ buffer: AVAudioPCMBuffer) {
        playerNode.scheduleBuffer(buffer)
    }
}

/// Synthesises and plays short audio cues during workout sessions.
/// All sounds are generated in PCM — no audio file assets required.
final class WorkoutSoundPlayer {
    static let shared = WorkoutSoundPlayer(output: EngineSoundOutput(sampleRate: 44100), log: .shared)

    private let output: WorkoutSoundOutput
    private let log: DiagnosticsLog
    private let sampleRate: Double = 44100

    init(output: WorkoutSoundOutput, log: DiagnosticsLog) {
        self.output = output
        self.log = log
    }

    // MARK: - Public sound events

    /// Short sharp tick — played at 3, 2, and 1 second remaining during rest.
    func playCountdownTick() {
        play(makeTickBuffer())
    }

    /// Energetic ascending two-tone "go" — played when rest ends and the next set begins.
    func playRestComplete() {
        play(makeGoBuffer())
    }

    /// Soft single-tone chime — played when the session advances to a new exercise.
    func playNewExerciseChime() {
        play(makeChimeBuffer())
    }

    // MARK: - Engine helpers

    /// Starts the engine whenever it is not running — iOS stops it on an
    /// interruption or a route change — and restarts the node with it.
    private func play(_ buffer: AVAudioPCMBuffer?) {
        guard let buffer else { return }
        if !output.isEngineRunning {
            do {
                try output.activateSession()
                try output.startEngine()
            } catch {
                log.recordAudioError("workout_sound.start", error: error)
                return
            }
            output.restartNode()
        } else if !output.isNodePlaying {
            output.restartNode()
        }
        output.schedule(buffer)
    }

    // MARK: - Buffer synthesis

    /// 80 ms high-pitched tick (1200 Hz) with a sharp exponential decay.
    private func makeTickBuffer() -> AVAudioPCMBuffer? {
        let format = AVAudioFormat(standardFormatWithSampleRate: sampleRate, channels: 1)!
        let frames = AVAudioFrameCount(sampleRate * 0.08)
        guard let buf = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: frames) else { return nil }
        buf.frameLength = frames
        let s = buf.floatChannelData![0]
        for i in 0..<Int(frames) {
            let t = Double(i) / sampleRate
            s[i] = Float(sin(2 * .pi * 1200 * t)) * Float(exp(-t * 50)) * 0.45
        }
        return buf
    }

    /// 600 ms ascending two-tone chime (E5 → A5) — signals "go".
    private func makeGoBuffer() -> AVAudioPCMBuffer? {
        let format = AVAudioFormat(standardFormatWithSampleRate: sampleRate, channels: 1)!
        let frames = AVAudioFrameCount(sampleRate * 0.6)
        guard let buf = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: frames) else { return nil }
        buf.frameLength = frames
        let s = buf.floatChannelData![0]
        let tones: [(freq: Double, onset: Double, decay: Double, amp: Float)] = [
            (659, 0.00, 9,  0.45),   // E5
            (880, 0.22, 7,  0.45),   // A5
        ]
        for i in 0..<Int(frames) {
            let t = Double(i) / sampleRate
            var v: Float = 0
            for tone in tones {
                guard t >= tone.onset else { continue }
                let lt = t - tone.onset
                v += Float(sin(2 * .pi * tone.freq * t)) * Float(exp(-lt * tone.decay)) * tone.amp
            }
            s[i] = v
        }
        return buf
    }

    /// 500 ms soft single-tone chime (C5, 523 Hz) — signals a new exercise.
    private func makeChimeBuffer() -> AVAudioPCMBuffer? {
        let format = AVAudioFormat(standardFormatWithSampleRate: sampleRate, channels: 1)!
        let frames = AVAudioFrameCount(sampleRate * 0.5)
        guard let buf = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: frames) else { return nil }
        buf.frameLength = frames
        let s = buf.floatChannelData![0]
        for i in 0..<Int(frames) {
            let t = Double(i) / sampleRate
            s[i] = Float(sin(2 * .pi * 523 * t)) * Float(exp(-t * 5)) * 0.28
        }
        return buf
    }
}
