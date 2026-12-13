package extract

var airbnb = platform{
	name:    "airbnb",
	title:   "Airbnb",
	domains: []string{"airbnb.com"},
	notes: `- The reference is the confirmation code.
- Cancellation emails usually have no confirmation code and no year; use them when they are there.
- "N guests" is the total number of people.`,
}
