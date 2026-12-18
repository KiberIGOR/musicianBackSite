package workers

import (
	"fmt"
	"time"
)

// duePeriods — все даты списания от следующего месяца после регистрации
// до now включительно. День берётся из createdAt в локации loc. Если в
// месяце нет такого числа, дата сдвигается на последний день этого месяца,
// а дальше снова считается от исходного дня.
func duePeriods(createdAt, now time.Time, loc *time.Location) []time.Time {
	if loc == nil {
		loc = time.Local
	}
	created := createdAt.In(loc)
	now = now.In(loc)
	day := created.Day()
	createdDay := time.Date(created.Year(), created.Month(), created.Day(), 0, 0, 0, 0, loc)

	year, month, _ := created.Date()
	year, month = nextMonth(year, month)

	periods := make([]time.Time, 0, 12)
	for range 1200 {
		period := billingDate(year, month, day, loc)
		if period.After(now) {
			break
		}
		if period.After(createdDay) {
			periods = append(periods, period)
		}
		year, month = nextMonth(year, month)
	}
	return periods
}

// openBillingPeriods — периоды, которые ещё нужно закрыть.
// Пока у музыканта нет ни одной строки, берётся только последняя дата:
// месяцы до начала учёта повторно не списываются. Дальше добираются
// пропуски от первой уже записанной даты.
func openBillingPeriods(due []time.Time, recorded map[string]struct{}) []time.Time {
	if len(due) == 0 {
		return nil
	}
	if len(recorded) == 0 {
		return due[len(due)-1:]
	}

	earliest := ""
	for period := range recorded {
		if earliest == "" || period < earliest {
			earliest = period
		}
	}

	open := make([]time.Time, 0, len(due))
	for _, period := range due {
		key := billingPeriodKey(period)
		if key < earliest {
			continue
		}
		if _, done := recorded[key]; done {
			continue
		}
		open = append(open, period)
	}
	return open
}

// latestDuePeriod возвращает ближайшую уже наступившую дату списания.
// false означает, что с регистрации ещё не прошёл полный месяц.
func latestDuePeriod(createdAt, now time.Time, loc *time.Location) (time.Time, bool) {
	periods := duePeriods(createdAt, now, loc)
	if len(periods) == 0 {
		return time.Time{}, false
	}
	return periods[len(periods)-1], true
}

// billingDate собирает дату списания в указанном месяце.
// Если day больше числа дней в этом месяце, берётся его последний день.
func billingDate(year int, month time.Month, day int, loc *time.Location) time.Time {
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, loc).Day()
	if day > last {
		day = last
	}
	return time.Date(year, month, day, 0, 0, 0, 0, loc)
}

// nextMonth возвращает следующий календарный месяц, с переходом через декабрь.
func nextMonth(year int, month time.Month) (int, time.Month) {
	if month == time.December {
		return year + 1, time.January
	}
	return year, month + 1
}

// billingPeriodKey переводит дату списания в ключ периода ГГГГ-ММ-ДД
// в той локации, в которой эта дата посчитана.
func billingPeriodKey(t time.Time) string {
	year, month, day := t.Date()
	return fmt.Sprintf("%04d-%02d-%02d", year, int(month), day)
}
