package analytics

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
)

// Best times compare posts at the same age (about seven days), relative to the usual result of their account, in
// weekday x 3-hour blocks of the brand's time zone. It only compares times that were actually tried and shows a
// correlation, not a cause.

const (
	bestMinAge    = 7 * 24 * time.Hour
	blockHours    = 3
	minPerAccount = 10 // posts before an account's median means something
	minPerBucket  = 5
	minTotal      = 20
	minBuckets    = 3
	// DefaultLookbackDays is how far back best times look.
	DefaultLookbackDays = 90
)

// TimeSlot is one bucket. Score is the median result relative to the account's usual (1.0 = typical).
type TimeSlot struct {
	Weekday  *int    `json:"weekday,omitempty"` // 0 = Sunday
	HourFrom *int    `json:"hour_from,omitempty"`
	HourTo   *int    `json:"hour_to,omitempty"`
	Score    float64 `json:"score"`
	Posts    int     `json:"posts"`
}

// BestTimes is the answer. Enough is false when the data cannot support one.
type BestTimes struct {
	Enough bool `json:"enough_data"`
	// Level says what Slots are: "weekday_and_time", or "time_of_day" when there are too few posts for both.
	Level    string     `json:"level,omitempty"`
	Slots    []TimeSlot `json:"slots"`
	Weekdays []TimeSlot `json:"weekdays"`
	Posts    int        `json:"posts_analysed"`
	Message  string     `json:"message"`
	Excluded []string   `json:"excluded_providers"`
}

type scored struct {
	post           uuid.UUID
	account        uuid.UUID
	format         string
	weekday, block int
	value          float64
}

// atSevenDays is the snapshot nearest the seventh day after publishing, accepting days 6 to 9.
func atSevenDays(p *Post) (values, bool) {
	published := day(p.PublishedAt, p.zone)
	var best values
	bestGap := 99
	for _, s := range p.history {
		age := int(s.day.Sub(published) / (24 * time.Hour))
		if gap := max(age-7, 7-age); age >= 6 && age <= 9 && gap < bestGap {
			best, bestGap = s.v, gap
		}
	}
	return best, bestGap < 99
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	v := slices.Clone(values)
	slices.Sort(v)
	n := len(v)
	if n%2 == 1 {
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}

// scores turns posts into results relative to their account. One account uses one definition of engagement: the
// platform's total when every post has it, else the sum of the interactions every post has.
func scores(posts []*Post) []scored {
	type sample struct {
		p *Post
		v values
	}
	byAccount := map[uuid.UUID][]sample{}
	for _, p := range posts {
		if v, ok := atSevenDays(p); ok && !p.unreliable {
			byAccount[p.AccountID] = append(byAccount[p.AccountID], sample{p, v})
		}
	}
	var out []scored
	for account, samples := range byAccount {
		if len(samples) < minPerAccount {
			continue
		}
		// The snapshot's engagements field is already a derived sum; recompute from the parts all posts share.
		common := []int{mLikes, mComments, mShares, mSaves}
		common = slices.DeleteFunc(common, func(i int) bool {
			return slices.ContainsFunc(samples, func(s sample) bool { return s.v[i] == nil })
		})
		totalEverywhere := !slices.ContainsFunc(samples, func(s sample) bool { return s.v[mEngagements] == nil }) &&
			!slices.ContainsFunc(samples, func(s sample) bool { return !s.p.hasTotal })
		if !totalEverywhere && len(common) == 0 {
			continue
		}
		eng := make([]float64, len(samples))
		byFormat := map[string][]float64{}
		for i, s := range samples {
			var total int64
			if totalEverywhere {
				total = *s.v[mEngagements]
			} else {
				for _, m := range common {
					total += *s.v[m]
				}
			}
			eng[i] = float64(total)
			byFormat[s.p.Format] = append(byFormat[s.p.Format], eng[i])
		}
		usual := median(eng)
		for i, s := range samples {
			base := usual
			if f := byFormat[s.p.Format]; len(f) >= minPerAccount {
				base = median(f) // a reel is compared with reels when there are enough
			}
			loc, err := time.LoadLocation(s.p.zone)
			if err != nil {
				loc = time.UTC
			}
			at := s.p.PublishedAt.In(loc)
			out = append(out, scored{post: s.p.PostID, account: account, format: s.p.Format, weekday: int(at.Weekday()), block: at.Hour() / blockHours,
				value: (eng[i] + 1) / (base + 1)})
		}
	}
	return out
}

// buckets groups by key. A post published on several platforms is one sample: its results are averaged.
func buckets(all []scored, key func(scored) [2]int) map[[2]int][]float64 {
	type id struct {
		key  [2]int
		post uuid.UUID
	}
	perPost := map[id][]float64{}
	for _, s := range all {
		k := id{key(s), s.post}
		perPost[k] = append(perPost[k], s.value)
	}
	out := map[[2]int][]float64{}
	for k, v := range perPost {
		var total float64
		for _, x := range v {
			total += x
		}
		out[k.key] = append(out[k.key], total/float64(len(v)))
	}
	return out
}

func ranked(groups map[[2]int][]float64, slot func(k [2]int) TimeSlot) []TimeSlot {
	out := []TimeSlot{}
	for k, v := range groups {
		if len(v) >= minPerBucket {
			s := slot(k)
			s.Score, s.Posts = float64(int(median(v)*100+0.5))/100, len(v)
			out = append(out, s)
		}
	}
	if len(out) < minBuckets { // one or two buckets cannot say which time is best
		return []TimeSlot{}
	}
	num := func(p *int) int {
		if p == nil {
			return 0
		}
		return *p
	}
	slices.SortFunc(out, func(a, b TimeSlot) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(b.Posts, a.Posts), cmp.Compare(num(a.Weekday), num(b.Weekday)),
			cmp.Compare(num(a.HourFrom), num(b.HourFrom)))
	})
	return out
}

func analyse(all []scored) BestTimes {
	posts := map[uuid.UUID]bool{}
	for _, s := range all {
		posts[s.post] = true
	}
	res := BestTimes{Slots: []TimeSlot{}, Weekdays: []TimeSlot{}, Posts: len(posts)}
	notEnough := "ข้อมูลยังไม่พอ (not enough data): ต้องมีโพสต์อายุ 7 วันขึ้นไปอย่างน้อย 20 โพสต์ กระจายอย่างน้อย 3 ช่วงเวลา ช่วงละ 5 โพสต์"
	if len(posts) < minTotal {
		res.Message = notEnough
		return res
	}
	hours := func(block int) (*int, *int) {
		from, to := block*blockHours, (block+1)*blockHours
		return &from, &to
	}
	res.Slots = ranked(buckets(all, func(s scored) [2]int { return [2]int{s.weekday, s.block} }), func(k [2]int) TimeSlot {
		from, to := hours(k[1])
		weekday := k[0]
		return TimeSlot{Weekday: &weekday, HourFrom: from, HourTo: to}
	})
	res.Level = "weekday_and_time"
	if len(res.Slots) == 0 {
		res.Level = "time_of_day"
		res.Slots = ranked(buckets(all, func(s scored) [2]int { return [2]int{0, s.block} }), func(k [2]int) TimeSlot {
			from, to := hours(k[1])
			return TimeSlot{HourFrom: from, HourTo: to}
		})
	}
	res.Weekdays = ranked(buckets(all, func(s scored) [2]int { return [2]int{s.weekday, 0} }), func(k [2]int) TimeSlot {
		weekday := k[0]
		return TimeSlot{Weekday: &weekday}
	})
	res.Enough = len(res.Slots) > 0 || len(res.Weekdays) > 0
	if !res.Enough {
		res.Level, res.Message = "", notEnough
		return res
	}
	res.Message = "เปรียบเทียบเฉพาะเวลาที่เคยโพสต์จริง เป็นความสัมพันธ์ ไม่ใช่สาเหตุ (score 1.0 = ผลปกติของบัญชี)"
	return res
}

// Best analyses the posts published in the last lookback days that are at least seven days old.
func (r *Reports) Best(ctx context.Context, f Filter, lookbackDays int) (BestTimes, error) {
	if lookbackDays <= 0 {
		lookbackDays = DefaultLookbackDays
	}
	now := r.now()
	f.To = day(now, "UTC").AddDate(0, 0, 1)
	posts, err := r.load(ctx, f, now.AddDate(0, 0, -min(lookbackDays, 365)))
	if err != nil {
		return BestTimes{}, err
	}
	posts = slices.DeleteFunc(posts, func(p *Post) bool { return p.ToDate || now.Sub(p.PublishedAt) < bestMinAge })
	return analyse(scores(posts)), nil
}
