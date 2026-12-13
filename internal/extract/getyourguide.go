package extract

var getYourGuide = platform{
	name:    "getyourguide",
	title:   "GetYourGuide",
	domains: []string{"getyourguide.com"},
	notes: `- The reference is the "Reference number" or "Booking reference": "GYG" followed by letters and digits.
- In a change email each changed value shows the new value first and the old one crossed out after it.
  Old values go in "match", new ones in "set".`,
}
