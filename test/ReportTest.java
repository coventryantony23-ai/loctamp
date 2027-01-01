package com.loctamp.app;

import java.util.Arrays;
import java.util.Collections;

/** Run with test/run.sh. Needs only Java. */
public class ReportTest {
    static void has(String s, String part, boolean want) {
        if (s.contains(part) != want) throw new AssertionError((want ? "missing: " : "should not contain: ") + part + "\n" + s);
    }
    public static void main(String[] a) {
        Ev w = new Ev(); w.ts = 1000000000000L; w.kind = "Wi-Fi"; w.title = "Joined a Wi-Fi network"; w.net = "MyHome"; w.info = "MyHome\nRouter MAC: aa:bb"; w.locked = true;
        Ev d = new Ev(); d.ts = 1000000061000L; d.kind = "Debug"; d.title = "Wireless debugging turned on"; d.answer = "No"; d.note = "At work\nphone at home";
        java.util.List<String[]> bt = Collections.singletonList(new String[]{"Headphones", "11:22:33:44:55:66", "x"}), none = Collections.emptyList();
        String s = Report.build("Phone", 0, Arrays.asList(w, d), bt, none, true, false);
        has(s, "MyHome", false); has(s, "[hidden]; Router MAC: aa:bb", true); has(s, "phone locked", true);
        has(s, "2001-09-09 01:47:41 | Debug", true); has(s, "Was this me? No | My note: At work; phone at home", true); has(s, "11:22:33:44:55:66", true);
        s = Report.build("Phone", 0, Arrays.asList(w, d), bt, none, false, true);
        has(s, "Joined", false); has(s, "Wireless debugging", true);
        has(Report.build("Phone", 0, Collections.<Ev>emptyList(), none, none, true, false), "None", true);
        System.out.println("Report tests passed");
    }
}
