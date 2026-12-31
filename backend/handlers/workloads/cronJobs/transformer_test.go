package cronjobs

import (
	"testing"
	"time"

	appV1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestTransformCronJobsListPreservesDistinctStatusTimes(t *testing.T) {
	lastSchedule := metav1.NewTime(time.Date(2026, time.December, 30, 10, 0, 0, 0, time.UTC))
	lastSuccess := metav1.NewTime(lastSchedule.Add(time.Minute))
	cronJobs := []appV1.CronJob{{
		ObjectMeta: metav1.ObjectMeta{Name: "report", Namespace: "default"},
		Status: appV1.CronJobStatus{
			LastScheduleTime:   &lastSchedule,
			LastSuccessfulTime: &lastSuccess,
		},
	}}

	got := TransformCronJobsList(cronJobs)
	if len(got) != 1 {
		t.Fatalf("TransformCronJobsList() returned %d entries, want 1", len(got))
	}
	if got[0].Status.LastScheduleTime == nil || !got[0].Status.LastScheduleTime.Time.Equal(lastSchedule.Time) {
		t.Errorf("lastScheduleTime = %v, want %v", got[0].Status.LastScheduleTime, &lastSchedule)
	}
	if got[0].Status.LastSuccessfulTime == nil || !got[0].Status.LastSuccessfulTime.Time.Equal(lastSuccess.Time) {
		t.Errorf("lastSuccessfulTime = %v, want %v", got[0].Status.LastSuccessfulTime, &lastSuccess)
	}
}
