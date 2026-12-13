package extract

var viator = platform{
	name:    "viator",
	title:   "Viator",
	domains: []string{"viator.com", "tripadvisor.com"},
	notes: `- The reference is "BR-" followed by digits. Always write it in that form, even where the email shows
  only the digits.
- In an amendment the list of changes gives the new values, while "Travel Date" in the booking details
  still shows the old date.
- A tour grade or tour option like "… 10:30" or "TG2~09:00" carries the start time.`,
}
