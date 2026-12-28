package demo

import (
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/datetime"
)

var dateSkeletonDemo = Demo{
	ID: "dateskeleton",
	Default: State{
		"locale":   "fr",
		"time":     "2026-12-05T15:04:05",
		"zone":     "Europe/Paris",
		"hc":       "",
		"skeleton": "yMMMEdjm",
	},
	render: renderDateSkeleton,
}

// DateSkeletonPresets each show a skeleton feature.
var DateSkeletonPresets = []string{
	"yMMMEdjm", "yMMMd", "MMMMEEEEd", "yMd", "jm", "Hms", "jmz", "jmv", "Bhm",
	"GGGGy", "LLLL", "jmmssSSS", "yQQQQ", "jmX", "yD", "jmVVVV", "Cm",
}

type dateSkeletonView struct {
	Tag, Dir, Skeleton string
	Errs               []string
	// Result is the time in the format, or Err why datetime.Skeleton failed.
	Result, Err string
}

func renderDateSkeleton(s State) templ.Component {
	var v dateSkeletonView
	tag, err := parseTag(withKeyword(s["locale"], "hc", s["hc"]))
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.Tag, v.Dir = tag.String(), dir(tag)
	v.Skeleton = strings.TrimSpace(s["skeleton"])
	f, err := datetime.Skeleton(tag, v.Skeleton)
	if err != nil {
		v.Err = err.Error()
		return dateSkeletonResult(v)
	}
	t, err := parseTime(s["time"], s["zone"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
		return dateSkeletonResult(v)
	}
	v.Result = f.Format(t)
	return dateSkeletonResult(v)
}
