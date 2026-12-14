import SwiftUI
import AuthKit

struct CalendarView: View {
    enum DisplayMode: String, CaseIterable {
        case month = "Month"
        case week  = "Week"
    }

    private let cal = Calendar.current

    // "yyyy-MM-dd" key used to bucket logs by local calendar day
    static let dayKey: DateFormatter = {
        let f = DateFormatter()
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    @State private var displayMode: DisplayMode = .month
    @State private var referenceDate = Date()
    @State private var selectedDate  = Date()
    @State private var month = LoadState<CalendarMonth>()
    @State private var selectedScheduledWorkout: ScheduledWorkout?
    @State private var selectedQueuedWorkout: QueuedWorkout?
    @State private var showScheduleSheet = false
    private let fetchMonth: () async throws -> CalendarMonth

    init(fetchMonth: @escaping () async throws -> CalendarMonth = CalendarMonth.fetch) {
        self.fetchMonth = fetchMonth
    }

    // weekday column headers ordered Sunday–Saturday
    private static let weekdaySymbols: [String] = {
        var cal = Calendar.current
        return cal.veryShortStandaloneWeekdaySymbols
    }()

    var body: some View {
        ScrollView {
            VStack(spacing: 0) {
                Picker("Display mode", selection: $displayMode) {
                    ForEach(DisplayMode.allCases, id: \.self) { mode in
                        Text(mode.rawValue).tag(mode)
                    }
                }
                .pickerStyle(.segmented)
                .padding(.horizontal)
                .padding(.top, 8)

                navigationHeader
                    .padding(.horizontal)
                    .padding(.top, 8)

                Group {
                    if displayMode == .month {
                        monthGrid
                    } else {
                        weekStrip
                    }
                }
                .padding(.horizontal, 4)
                // Seven fixed columns share the width; past this a two-digit day
                // no longer fits its column. The day's workouts below scale fully.
                .dynamicTypeSize(...DynamicTypeSize.xxxLarge)

                Divider()
                    .padding(.top, 12)

                LoadStateView(month, failedTitle: "Couldn't Load Schedule", retry: load) { loaded in
                    VStack(alignment: .leading, spacing: 20) {
                        if cal.isDateInToday(selectedDate) {
                            // When today is selected, replace the generic section with the
                            // Today's Workouts section.
                            todaysWorkoutsSection
                        } else {
                            // A non-today day is selected: show only that day's workouts.
                            selectedDaySection
                        }
                        // The week's plan, unscheduled workouts included, editable in place.
                        ThisWeekSection(
                            scheduled: loaded.scheduled,
                            queued: loaded.queued,
                            includesToday: !cal.isDateInToday(selectedDate),
                            onChanged: { Task { await reload() } },
                            onOpenScheduled: { selectedScheduledWorkout = $0 },
                            onOpenQueued: { selectedQueuedWorkout = $0 }
                        )
                    }
                } empty: {
                    EmptyView()
                }
                .padding(.horizontal)
                .padding(.top, 12)
                .padding(.bottom, 24)
            }
        }
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button { showScheduleSheet = true } label: {
                    Image(systemName: "plus")
                }
            }
        }
        .sheet(isPresented: $showScheduleSheet) {
            ScheduleWorkoutSheet(initialDate: selectedDate) { _ in
                Task { await load() }
            }
        }
        .task { await load() }
        .refreshable { await load() }
        .navigationDestination(item: $selectedScheduledWorkout) { sw in
            WorkoutDetailView(scheduledWorkout: sw)
        }
        .navigationDestination(item: $selectedQueuedWorkout) { q in
            WorkoutDetailView(workoutId: q.workoutId ?? "", workoutName: q.workoutName)
        }
    }

    // MARK: - Navigation header

    private var navigationHeader: some View {
        HStack {
            Button { navigate(-1) } label: {
                Image(systemName: "chevron.left")
                    .foregroundStyle(.primary)
                    .padding(8)
            }
            Spacer()
            Text(headerTitle)
                .font(.headline)
                .lineLimit(1)
                .minimumScaleFactor(0.5)
            Spacer()
            Button { navigate(1) } label: {
                Image(systemName: "chevron.right")
                    .foregroundStyle(.primary)
                    .padding(8)
            }
        }
    }

    // MARK: - Month grid

    private var monthGrid: some View {
        VStack(spacing: 4) {
            // Weekday symbols row
            HStack(spacing: 0) {
                ForEach(0..<7, id: \.self) { i in
                    Text(Self.weekdaySymbols[i])
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                        .frame(maxWidth: .infinity)
                }
            }
            .padding(.vertical, 6)

            // 6-row × 7-column grid
            LazyVGrid(
                columns: Array(repeating: GridItem(.flexible(), spacing: 0), count: 7),
                spacing: 4
            ) {
                ForEach(monthDays, id: \.self) { date in
                    dayCell(date, dimmed: !isInCurrentMonth(date))
                }
            }
        }
    }

    // MARK: - Week strip

    private var weekStrip: some View {
        HStack(spacing: 0) {
            ForEach(weekDays, id: \.self) { date in
                VStack(spacing: 2) {
                    Text(date.formatted(.dateTime.weekday(.abbreviated)))
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                    dayCell(date, dimmed: false)
                }
                .frame(maxWidth: .infinity)
            }
        }
        .padding(.top, 8)
    }

    // MARK: - Day cell

    private static func dotColor(_ dot: CalendarDayDot) -> Color {
        switch dot {
        case .done: return Color.Theme.success
        case .coach: return Color.Theme.coach
        case .scheduled: return Color.Theme.accent
        }
    }

    private func dayCell(_ date: Date, dimmed: Bool) -> some View {
        let key        = Self.dayKey.string(from: date)
        let isSelected = cal.isDate(date, inSameDayAs: selectedDate)
        let isToday    = cal.isDateInToday(date)
        let scheduled  = scheduledForDay(date)
        let completed  = month.value?.completedKeys.contains(key) ?? false

        return Button {
            selectedDate = date
        } label: {
            VStack(spacing: 2) {
                CalendarDayNumber(
                    day: cal.component(.day, from: date),
                    isSelected: isSelected,
                    isToday: isToday,
                    dimmed: dimmed
                )

                // Indicator dots: green = done (a logged scheduled workout, or a
                // log nothing was scheduled for); a workout still to do uses its
                // own color — purple = coach-assigned, accent = self-scheduled
                // — matching that workout's row/stripe elsewhere.
                HStack(spacing: 2) {
                    let dots = CalendarDayDot.dots(scheduled: scheduled, dayHasLog: completed)
                    ForEach(Array(dots.enumerated()), id: \.offset) { _, dot in
                        Circle()
                            .fill(Self.dotColor(dot))
                            .frame(width: 5, height: 5)
                    }
                }
                .frame(height: 6)
            }
            .padding(.vertical, 4)
            .frame(maxWidth: .infinity)
        }
        .buttonStyle(.plain)
    }

    // MARK: - Selected-day section

    private var selectedDaySection: some View {
        let workouts = scheduledForDay(selectedDate)
        return VStack(alignment: .leading, spacing: 10) {
            Text(selectedDate.formatted(.dateTime.weekday(.wide).month(.wide).day()))
                .font(.subheadline.weight(.semibold))

            if workouts.isEmpty {
                Text("Nothing on the calendar this day")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            } else {
                ForEach(workouts) { sw in
                    TodayWorkoutRow(scheduledWorkout: sw) {
                        selectedScheduledWorkout = sw
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    // MARK: - Today's Workouts section

    private var todayWorkouts: [ScheduledWorkout] {
        scheduledForDay(Date())
    }

    /// Workouts pinned to today's weekday, still to do today (#3464).
    private var pinnedToday: [QueuedWorkout] {
        ScheduleWeek.pinnedToday(month.value?.queued ?? [])
    }

    @ViewBuilder
    private var todaysWorkoutsSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Today's Workouts")
                .font(.subheadline.weight(.semibold))

            if todayWorkouts.isEmpty && pinnedToday.isEmpty {
                Text("Nothing on the calendar today")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            } else {
                ForEach(todayWorkouts) { sw in
                    TodayWorkoutRow(scheduledWorkout: sw) {
                        selectedScheduledWorkout = sw
                    }
                    if sw.id != todayWorkouts.last?.id || !pinnedToday.isEmpty {
                        Divider()
                    }
                }
                ForEach(pinnedToday) { item in
                    PinnedWorkoutRow(
                        item: item,
                        dayLabel: "Today",
                        onOpen: item.workoutId == nil ? nil : { selectedQueuedWorkout = item }
                    )
                    if item.id != pinnedToday.last?.id {
                        Divider()
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    // MARK: - Computed properties

    private var headerTitle: String {
        if displayMode == .month {
            let comps = cal.dateComponents([.year, .month], from: referenceDate)
            let first = cal.date(from: comps) ?? referenceDate
            return first.formatted(.dateTime.month(.wide).year())
        } else {
            let days = weekDays
            guard let first = days.first, let last = days.last else { return "" }
            let f = first.formatted(.dateTime.month(.abbreviated).day())
            let l = last.formatted(.dateTime.month(.abbreviated).day().year())
            return "\(f) – \(l)"
        }
    }

    /// 42 dates (6 rows × 7 cols) starting from the Sunday of the week containing the 1st.
    private var monthDays: [Date] {
        let comps = cal.dateComponents([.year, .month], from: referenceDate)
        guard let firstOfMonth = cal.date(from: comps) else { return [] }
        let leadingDays = cal.component(.weekday, from: firstOfMonth) - 1
        guard let startDate = cal.date(byAdding: .day, value: -leadingDays, to: firstOfMonth) else { return [] }
        return (0..<42).compactMap { cal.date(byAdding: .day, value: $0, to: startDate) }
    }

    /// 7 dates for the week containing referenceDate (Sunday-anchored).
    private var weekDays: [Date] {
        let comps = cal.dateComponents([.yearForWeekOfYear, .weekOfYear], from: referenceDate)
        guard let startOfWeek = cal.date(from: comps) else { return [] }
        return (0..<7).compactMap { cal.date(byAdding: .day, value: $0, to: startOfWeek) }
    }

    private func isInCurrentMonth(_ date: Date) -> Bool {
        cal.isDate(date, equalTo: referenceDate, toGranularity: .month)
    }

    private func navigate(_ direction: Int) {
        if displayMode == .month {
            referenceDate = cal.date(byAdding: .month, value: direction, to: referenceDate) ?? referenceDate
        } else {
            referenceDate = cal.date(byAdding: .weekOfYear, value: direction, to: referenceDate) ?? referenceDate
        }
    }

    private func scheduledForDay(_ date: Date) -> [ScheduledWorkout] {
        (month.value?.scheduled ?? []).filter { sw in
            guard let d = sw.parsedDate else { return false }
            return cal.isDate(d, inSameDayAs: date)
        }
    }

    // MARK: - Data

    /// Refreshes after an edit without blanking the screen: on failure the
    /// schedule already shown stays.
    private func reload() async {
        if let fresh = try? await fetchMonth() {
            month.finish(.success(fresh), isEmpty: { _ in false })
        }
    }

    private func load() async {
        month.begin()
        do {
            month.finish(.success(try await fetchMonth()), isEmpty: { _ in false })
        } catch {
            month.finish(.failure(error), isEmpty: { _ in false })
        }
    }
}

/// A day's number in the month grid or week strip, inside its accent circle
/// when selected (filled) or today (outlined). Its own view so the circle
/// scales with the capped text size the grid sets, not the screen's.
private struct CalendarDayNumber: View {
    let day: Int
    let isSelected: Bool
    let isToday: Bool
    let dimmed: Bool

    @ScaledMetric(relativeTo: .callout) private var diameter: CGFloat = 30

    var body: some View {
        ZStack {
            if isSelected {
                Circle()
                    .fill(Color.Theme.accent)
            } else if isToday {
                Circle()
                    .stroke(Color.Theme.accent, lineWidth: 1.5)
            }
            Text("\(day)")
                .font(.callout)
                .lineLimit(1)
                .minimumScaleFactor(0.7)
                .foregroundStyle(
                    isSelected ? Color.Theme.onTint :
                    dimmed      ? Color.secondary.opacity(0.4) :
                                 Color.primary
                )
        }
        .frame(width: diameter, height: diameter)
    }
}

/// What Upcoming draws: scheduled workouts, the days with a logged workout,
/// and this week's workouts with no day yet. Any fetch failing fails the
/// load (ADR 057).
struct CalendarMonth {
    var scheduled: [ScheduledWorkout]
    var completedKeys: Set<String>   // "yyyy-MM-dd" strings
    /// The unscheduled queue as Home shows it: this week's workouts with no
    /// day yet, plus carried-over "Missed" ones.
    var queued: [QueuedWorkout] = []

    static func fetch() async throws -> CalendarMonth {
        async let swFetch   = APIClient.shared.fetchScheduledWorkouts()
        async let logsFetch = APIClient.shared.fetchWorkoutLogs()
        async let queueFetch = APIClient.shared.listQueuedWorkouts()
        let scheduled = try await swFetch
        let logs = try await logsFetch
        let queued = try await queueFetch
        return CalendarMonth(scheduled: scheduled, completedKeys: Set(logs.compactMap { log -> String? in
            guard let d = log.parsedDate else { return nil }
            return CalendarView.dayKey.string(from: d)
        }), queued: queued)
    }
}
