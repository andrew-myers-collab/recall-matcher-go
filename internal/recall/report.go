package recall

import "fmt"

// StaleDays is the snapshot age (days) above which the report warns.
const StaleDays = 7

// AgeDays gives the age of a snapshot, or false when the fetch date is unknown.
func AgeDays(s Snapshot, now Date) (int, bool) {
	if s.Fetched.IsZero() {
		return 0, false
	}
	return now.DaysSince(s.Fetched), true
}

// StaleLines gives the warning line for old or undated data, or nothing.
// The exit code does not change.
func StaleLines(snaps []Snapshot, now Date) []string {
	oldest, known := 0, 0
	for _, s := range snaps {
		if age, ok := AgeDays(s, now); ok {
			if known == 0 || age > oldest {
				oldest = age
			}
			known++
		}
	}
	switch {
	case known > 0 && oldest > StaleDays:
		return []string{fmt.Sprintf("The recall data is %d days old. Refresh it before you rely on this check.", oldest)}
	case known < len(snaps):
		return []string{"The age of the recall data is unknown. Refresh it before you rely on this check."}
	}
	return nil
}

func snapshotInfo(s Snapshot, now Date) SnapshotInfo {
	info := SnapshotInfo{File: s.Path, Records: len(s.Recalls)}
	if age, ok := AgeDays(s, now); ok {
		fetched := s.Fetched.String()
		info.Fetched, info.AgeDays = &fetched, &age
	}
	return info
}

// BuildReport loads the files and checks every donation. read can be nil.
func BuildReport(read ReadFunc, donationPath, fdaPath, fsisPath string, includeClosed bool, now Date) (Report, error) {
	fda, err := LoadFDA(read, fdaPath)
	if err != nil {
		return Report{}, err
	}
	fsis, err := LoadFSIS(read, fsisPath)
	if err != nil {
		return Report{}, err
	}
	donations, err := LoadDonations(read, donationPath)
	if err != nil {
		return Report{}, err
	}
	rep := CheckAll(donations, fda, fsis, includeClosed)
	rep.AgeLines = StaleLines([]Snapshot{fda, fsis}, now)
	rep.FDAInfo, rep.FSISInfo = snapshotInfo(fda, now), snapshotInfo(fsis, now)
	return rep, nil
}
