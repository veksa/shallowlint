package journal

// Subject is what a line of the journal is about. That a reason of the orders is called alike changes nothing here.
type Subject string

const (
	AboutPerson Subject = "person"
	AboutRefund Subject = "paid_back"
)

func Line(subject Subject, text string) string {
	return string(subject) + " " + text
}
