import type { Metadata } from "next";
import Link from "next/link";
import {
  Bullets,
  LegalPage,
  P,
  Section,
  SupportLink,
} from "../legal-ui";
import { operatorDetails } from "@/lib/operator.mjs";

// Read the operator from configuration per request, never at build time.
export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Privacy Policy — Levitate",
  description:
    "How Levitate collects, uses, shares, and retains your personal information.",
};

export default function PrivacyPolicy() {
  const { name: operator } = operatorDetails();
  return (
    <LegalPage title="Privacy Policy" lastUpdated="December 28, 2026">
      <P>
        Levitate is a fitness application operated by {operator} (&ldquo;we&rdquo;,
        &ldquo;us&rdquo;). This policy explains what personal information the
        Levitate iOS app and website collect, why we collect it, who we share it
        with, and the choices you have. It applies to the Levitate app and to
        this website.
      </P>

      <Section heading="Information we collect">
        <P>
          <strong>Account information.</strong> When you create an account we
          store your name and email address. If you use Sign in with Apple and
          choose to hide your email, we receive and store Apple&rsquo;s private
          relay address rather than your real one. We also assign your account
          an account identifier so we can keep your information connected to
          the correct account.
        </P>
        <P>
          <strong>Profile information.</strong> Your public profile has a
          handle and a display name, and can have a photo and a short bio if
          you add them. Other signed-in users can find your profile by
          searching for your handle or name, and can see it together with the
          number of people you follow and who follow you.
        </P>
        <P>
          <strong>Connections and social activity.</strong> We store who you
          follow, who follows you, follow requests, the people you have
          blocked, and invitations you send or accept. We also store what you
          post and send to other people: workouts you share to your activity,
          their captions, comments, fist bumps, workouts you send to a friend
          and the note you add, and reports you make about other users or
          their content.
        </P>
        <P>
          <strong>Notifications.</strong> If you allow notifications, we store
          the push token that Apple issues to your device, linked to your
          account, so that we can tell you about follow requests, fist bumps,
          comments, shared workouts and similar activity.
        </P>
        <P>
          <strong>Fitness and health information.</strong> Levitate exists to
          record training, so most of what we hold is content you enter:
        </P>
        <Bullets
          items={[
            "Workouts, exercises, sets, repetitions, weights, durations and distances you log",
            "Scheduled and queued workouts, routines, and weekly plans",
            "Injuries and pain reports you record against specific exercises",
            "The gyms you add to My Gyms, and the gym you pick when you log a session",
            "Equipment you own, such as bands and machines",
          ]}
        />
        <P>
          Injury and pain records describe your physical condition. We treat
          this as sensitive information and handle it with the same care as the
          rest of your account data.
        </P>
        <P>
          <strong>Content you upload.</strong> Photos you attach to exercises,
          documents you add to My Documents, and notes you write.
        </P>
        <P>
          <strong>Diagnostic information.</strong> Server error records may
          include your account identifier. We use these records to diagnose and
          fix faults, and keep them for 30 days.
        </P>
        <P>
          <strong>Crash diagnostics.</strong> When the app crashes, freezes, or
          is closed by iOS, Apple&rsquo;s MetricKit framework prepares a report
          on your device, and the app sends it to us the next time you open it
          while signed in. A report contains technical details of the crash or
          freeze (where in the app&rsquo;s code it happened, the type of error,
          and how long a freeze lasted), daily counts of how often iOS closed
          the app and why, and the app version and build, iOS version, device
          model, and when it happened. It does not contain your training data or
          anything you typed, and we do not collect the other performance
          measurements MetricKit offers, such as battery, memory, or launch
          time. Crash reports are linked to your account. A report from before
          you signed in is sent once you sign in, and signing out discards any
          that have not been sent yet. Apple may also send us crash reports from
          people who share analytics with app developers; those come with no
          account attached.
        </P>
        <P>
          <strong>Bug reports.</strong> When you report a problem with the bug
          button or <strong>Profile → Settings → Report a Problem</strong>, we
          receive what you write, a screenshot of the screen you were on (unless
          you remove it), and diagnostic details: the app version and build, iOS
          version, device model, which screen you were on, the time, and a short
          log of the screens you opened and the requests to our servers that
          failed in the previous 30 minutes. The log records only which screens
          and which requests, with identifiers removed. It never records what
          you typed or the contents of your training data. Nothing is sent until
          you tap Send, the report sheet lists everything that will be included,
          and the report is linked to your account.
        </P>
      </Section>

      <Section heading="How we use your information">
        <Bullets
          items={[
            "To provide the app: storing your training data and syncing it across your devices",
            "To operate the shared exercise catalog, including reviewing items you submit or flag",
            "To show your profile, and the activity you choose to share, to other people as described below",
            "To show the members of a gym totals of the activity logged there, as described below",
            "To send the notifications you have allowed",
            "To review reports about users and content, and act on them",
            "To keep the service secure, diagnose problems, and prevent abuse",
            "To respond when you contact support",
            "To investigate and fix problems you report from the app",
            "To find and fix the causes of crashes and freezes",
          ]}
        />
        <P>
          We do not use your information for advertising, we do not track you
          across other companies&rsquo; apps or websites, and we do not sell your
          personal information.
        </P>
      </Section>

      <Section heading="Who we share it with">
        <P>
          Levitate runs on servers we operate ourselves, and your training data
          stays there. We do not sell your personal information or share it for
          advertising. Apple provides Sign in with Apple and the MetricKit
          framework that prepares crash reports, under Apple&rsquo;s own privacy
          policy. Crash reports go only to our servers; we do not use a
          third-party crash-reporting service.
        </P>
        <P>
          Notifications are delivered through Apple&rsquo;s push notification
          service. To deliver one, we send Apple your device&rsquo;s push
          token and the text of the notification, which can include the name
          or handle of the person whose action it is about.
        </P>
        <P>
          Bug reports are the one exception, and only for the report itself. We
          send each report, including its screenshot, to Anthropic, whose Claude
          service reads it on our behalf so that it can be sorted: matched to a
          problem we already know about, or filed as a new one. The record we
          file in our private issue tracker, hosted by GitHub, is a summary in
          our own words with the diagnostic details and the failed requests. It
          does not include what you wrote, your screenshot, or your name, email,
          or account identifier.
        </P>
      </Section>

      <Section heading="Other people who can see your data">
        <P>
          Some parts of Levitate are shared by design. Exercises, movements, and
          corrections you submit to the public catalog are visible to other
          users, along with the contributor name attached to them.
        </P>
        <P>
          <strong>Your profile.</strong> Your handle, display name, photo, bio
          and follower counts are visible to other signed-in users, and so are
          the lists of who you follow and who follows you.
        </P>
        <P>
          <strong>Activity you share.</strong> A finished workout is shared to
          your activity only if you share it, or if you have turned on{" "}
          <strong>Share Workouts by Default</strong>. People allowed by your{" "}
          <strong>Who Can See My Activity</strong> setting can then see it,
          with its caption, and can comment on it or send a fist bump. Their
          comments and fist bumps are visible to the others who can see the
          post. If you turn on <strong>Public Share Cards</strong>, a summary
          of a shared workout (your handle and display name, the
          workout&rsquo;s name, date, duration and volume, and the display
          names of people you trained with) can be opened by anyone who has
          its link, without signing in.
        </P>
        <P>
          <strong>Weekly board.</strong> If you turn on{" "}
          <strong>Weekly Board</strong>, people you follow who also follow you,
          and who have turned it on too, see your sessions, training volume
          and streak for the week.
        </P>
        <P>
          <strong>Gym stats.</strong> If you pick a gym when you log a session,
          that session is counted in the gym&rsquo;s totals. People who have
          added the same gym see those totals on the gym&rsquo;s screen in the
          app: how many members it has, the average number of sessions a week,
          which parts of the day are busiest (morning, afternoon or evening,
          never a clock time), and the most used exercises and machines. The
          totals cover the last eight full weeks and never the current week.
          They are totals only. They never show names, a list of members, or
          who is at the gym. A figure is shown only when at least five
          different members are behind it; below that the app shows
          &ldquo;Not enough activity yet&rdquo;. You are counted unless you
          turn off <strong>Include My Activity in Gym Stats</strong> under{" "}
          <strong>Profile → Settings → Public Profile</strong>. When it is off,
          none of your sessions are counted at any gym, including sessions you
          logged before.
        </P>
        <P>
          <strong>Working out together and sending workouts.</strong> In a
          shared session, the other participants see the exercises, weights
          and repetitions you log as you log them. A workout you send to a
          friend, and its note, is visible to that friend.
        </P>
        <P>
          Workouts and logs you have not shared are not visible to other
          users. The one exception is gym stats, described above: sessions you
          log at a gym are counted in that gym&rsquo;s totals, which never show
          who trained. Your injuries, documents, bug reports and crash reports
          are not visible to other users. Bug reports and crash reports are
          seen only by the Levitate team. Reports you make about a user or
          their content are seen only by the Levitate team, not by the person
          you report.
        </P>
        <P>
          We may also disclose information if required by law, or to protect the
          rights, safety, or property of our users or ourselves.
        </P>
      </Section>

      <Section heading="Retention and deleting your account">
        <P>
          We keep your information for as long as your account exists. You can
          delete your account at any time from the app, under{" "}
          <strong>Profile → Settings → Delete Account</strong>. Deleting your account
          removes your profile and the training data associated with it,
          including workouts, logs, injuries, equipment, and documents. It also
          removes your profile photo, the lists of who you follow and who
          follows you, your shared activity, comments and fist bumps, your
          invitations, workouts you sent, and your device&rsquo;s push token.
        </P>
        <P>
          Contributions you made to the public exercise catalog may remain, since
          other users&rsquo; routines can depend on them, but they are no longer
          associated with your account. Backups may retain data for a short
          period before being overwritten in the normal course of operation.
          Server error records are kept for 30 days as described above.
        </P>
        <P>
          Bug reports are kept while your account exists, except their
          screenshots, which we delete 90 days after the report is sent.
          Deleting your account deletes your bug reports with it. Summaries
          already filed in our issue tracker remain, but they contain nothing
          that identifies you.
        </P>
        <P>
          Crash reports are deleted 30 days after we receive them, and deleting
          your account deletes them sooner.
        </P>
      </Section>

      <Section heading="Security">
        <P>
          Traffic between the app and our servers is encrypted in transit using
          TLS, and access to the production database is restricted to the
          service itself. No system is perfectly secure, and we cannot guarantee
          absolute security, but we take reasonable steps to protect your
          information.
        </P>
      </Section>

      <Section heading="Your choices and rights">
        <P>
          You can view and correct your profile in the app, delete individual
          entries such as workouts, injuries, or documents, and delete your
          entire account as described above. Under your public profile&rsquo;s
          settings you choose whether new followers need your approval
          (<strong>Approve Followers</strong>), who can see your activity,
          whether workouts are shared by default, whether public share cards
          are on, whether you appear on the weekly board, and whether your
          activity counts toward gym stats. You can block
          or report another user from their profile or from one of their
          posts, and report a comment. A block hides each of you from the
          other and ends any follows between you; you can unblock someone under{" "}
          <strong>Profile → Settings → Blocked</strong>, which does not restore those
          follows. You can turn notifications off in the app&rsquo;s
          notification settings or in iOS Settings. Before you send a bug report you
          can remove its screenshot, and you can hide the bug button under{" "}
          <strong>Profile → Settings</strong>. Depending on where you live, you may
          also have the right to request a copy of your information or to object
          to certain processing. Contact us at <SupportLink /> and we will
          respond as required by applicable law.
        </P>
      </Section>

      <Section heading="Children">
        <P>
          Levitate is not intended for anyone under 16, and we do not knowingly
          collect personal information from children under 16. If you believe a
          child has provided us with personal information, contact{" "}
          <SupportLink /> and we will delete it.
        </P>
      </Section>

      <Section heading="Changes to this policy">
        <P>
          We may update this policy as the app changes. When we do, we will
          revise the &ldquo;last updated&rdquo; date at the top of this page.
          Material changes will be communicated in the app.
        </P>
      </Section>

      <Section heading="Contact">
        <P>
          Questions about this policy or your information: <SupportLink />.
        </P>
        <P>
          See also our <Link href="/legal/terms" className="text-blue-600 hover:underline">Terms of Use</Link>.
        </P>
      </Section>
    </LegalPage>
  );
}
