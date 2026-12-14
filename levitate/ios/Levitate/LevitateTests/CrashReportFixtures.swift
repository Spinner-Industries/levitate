import Foundation

/// MetricKit jsonRepresentation() output, as delivered on a device. The
/// diagnostics match the API's fixtures in
/// levitate/api/internal/db/testdata/metrickit.
enum CrashReportFixtures {
    static let crashDiagnostic = """
    {
      "version" : "1.0.0",
      "callStackTree" : {
        "callStacks" : [
          {
            "threadAttributed" : false,
            "callStackRootFrames" : [
              {
                "binaryUUID" : "2B9A4B0B-6E1E-3C4A-9F0D-6A1D9F2E7C11",
                "offsetIntoBinaryTextSegment" : 4416,
                "sampleCount" : 1,
                "binaryName" : "libsystem_kernel.dylib",
                "address" : 7811923264
              }
            ]
          },
          {
            "threadAttributed" : true,
            "callStackRootFrames" : [
              {
                "binaryUUID" : "70B89F27-1634-3580-A695-57CDB41D7743",
                "offsetIntoBinaryTextSegment" : 165304,
                "sampleCount" : 1,
                "subFrames" : [
                  {
                    "binaryUUID" : "70B89F27-1634-3580-A695-57CDB41D7743",
                    "offsetIntoBinaryTextSegment" : 160832,
                    "sampleCount" : 1,
                    "binaryName" : "Levitate",
                    "address" : 4307124544
                  }
                ],
                "binaryName" : "Levitate",
                "address" : 4307129016
              }
            ]
          }
        ],
        "callStackPerThread" : true
      },
      "diagnosticMetaData" : {
        "appBuildVersion" : "701",
        "appVersion" : "1.1.0",
        "regionFormat" : "US",
        "exceptionType" : 1,
        "osVersion" : "iPhone OS 26.1 (23B85)",
        "deviceType" : "iPhone17,1",
        "signal" : 11,
        "exceptionCode" : 0,
        "platformArchitecture" : "arm64e",
        "terminationReason" : "Namespace SIGNAL, Code 11 Segmentation fault: 11",
        "bundleIdentifier" : "ScotSpinner.Levitate.staging",
        "isTestFlightApp" : true,
        "lowPowerModeEnabled" : false,
        "pid" : 4211
      }
    }
    """

    static let hangDiagnostic = """
    {
      "version" : "1.0.0",
      "callStackTree" : {
        "callStacks" : [
          {
            "threadAttributed" : true,
            "callStackRootFrames" : [
              {
                "binaryUUID" : "2B9A4B0B-6E1E-3C4A-9F0D-6A1D9F2E7C11",
                "offsetIntoBinaryTextSegment" : 3248,
                "sampleCount" : 20,
                "binaryName" : "libsystem_kernel.dylib",
                "address" : 7811922096
              }
            ]
          }
        ],
        "callStackPerThread" : true
      },
      "diagnosticMetaData" : {
        "appBuildVersion" : "700",
        "appVersion" : "1.1.0",
        "hangDuration" : "3.25 sec",
        "osVersion" : "iPhone OS 26.0 (23A341)",
        "deviceType" : "iPhone16,2",
        "platformArchitecture" : "arm64e",
        "pid" : 3982
      }
    }
    """

    static let cpuExceptionDiagnostic = """
    {
      "version" : "1.0.0",
      "callStackTree" : { "callStacks" : [], "callStackPerThread" : false },
      "diagnosticMetaData" : {
        "appBuildVersion" : "701", "appVersion" : "1.1.0", "osVersion" : "iPhone OS 26.1 (23B85)",
        "deviceType" : "iPhone17,1", "totalCPUTime" : "90 sec", "totalSampledTime" : "180 sec"
      }
    }
    """

    static let diskWriteDiagnostic = """
    {
      "version" : "1.0.0",
      "callStackTree" : { "callStacks" : [], "callStackPerThread" : false },
      "diagnosticMetaData" : {
        "appBuildVersion" : "701", "appVersion" : "1.1.0", "osVersion" : "iPhone OS 26.1 (23B85)",
        "deviceType" : "iPhone17,1", "writesCaused" : "2,147 MB"
      }
    }
    """

    /// An MXDiagnosticPayload with one of every diagnostic kind.
    static let diagnosticPayload = Data("""
    {
      "timeStampBegin" : "2026-10-21 14:00:00",
      "timeStampEnd" : "2026-10-21 14:03:00",
      "crashDiagnostics" : [ \(crashDiagnostic) ],
      "hangDiagnostics" : [ \(hangDiagnostic) ],
      "cpuExceptionDiagnostics" : [ \(cpuExceptionDiagnostic) ],
      "diskWriteExceptionDiagnostics" : [ \(diskWriteDiagnostic) ]
    }
    """.utf8)

    /// An MXMetricPayload: exit counts next to the performance sections the
    /// app must never send.
    static let metricPayload = Data("""
    {
      "appVersion" : "1.1.0",
      "timeStampBegin" : "2026-10-21 00:00:00",
      "timeStampEnd" : "2026-10-21 23:59:00",
      "metaData" : {
        "appBuildVersion" : "701",
        "osVersion" : "iPhone OS 26.1 (23B85)",
        "regionFormat" : "US",
        "deviceType" : "iPhone17,1",
        "platformArchitecture" : "arm64e"
      },
      "cpuMetrics" : { "cumulativeCPUTime" : "100 sec", "cumulativeCPUInstructions" : "200 kiloinstructions" },
      "memoryMetrics" : { "peakMemoryUsage" : "200 kB", "averageSuspendedMemory" : { "averageValue" : "100 kB" } },
      "applicationLaunchMetrics" : { "histogrammedTimeToFirstDrawKey" : { "histogramNumBuckets" : 1 } },
      "applicationExitMetrics" : {
        "foregroundExitData" : {
          "cumulativeMemoryResourceLimitExitCount" : 2,
          "cumulativeBadAccessExitCount" : 1,
          "cumulativeAbnormalExitCount" : 0,
          "cumulativeIllegalInstructionExitCount" : 0,
          "cumulativeAppWatchdogExitCount" : 1,
          "cumulativeNormalAppExitCount" : 7
        },
        "backgroundExitData" : {
          "cumulativeAbnormalExitCount" : 0,
          "cumulativeAppWatchdogExitCount" : 0,
          "cumulativeBadAccessExitCount" : 0,
          "cumulativeNormalAppExitCount" : 3,
          "cumulativeMemoryResourceLimitExitCount" : 0,
          "cumulativeCPUResourceLimitExitCount" : 0,
          "cumulativeMemoryPressureExitCount" : 4,
          "cumulativeIllegalInstructionExitCount" : 0,
          "cumulativeSuspendedWithLockedFileExitCount" : 0,
          "cumulativeBackgroundTaskAssertionTimeoutExitCount" : 1
        }
      }
    }
    """.utf8)
}
