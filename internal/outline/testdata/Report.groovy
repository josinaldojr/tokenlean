package reports

/** A report. */
class Report {
    String title

    def render(Map opts = [:]) {
        def s = "title: ${title} {x}"
        return s
    }

    static Report of(String t) {
        new Report(title: t)
    }

    private String clean(String raw) {
        raw.trim()
    }
}

trait Printable {
    abstract void print()
}

def helper(x) {
    x * 2
}
