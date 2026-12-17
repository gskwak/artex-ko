package db

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// Red and blue task workspaces are separate: categories are per team, a task
// keeps the team it was created with, and one team's category cannot be used
// by the other team's tasks.
func TestTaskTeamOwnership(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	defer d.Close()

	name := fmt.Sprintf("Team category %d", time.Now().UnixNano())
	red, err := d.CreateTaskCategory(name, "red")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.DeleteTaskCategory(red.ID) })
	// The same name is free in the other team.
	blue, err := d.CreateTaskCategory(name, "blue")
	if err != nil {
		t.Fatalf("same name in blue team: %v", err)
	}
	t.Cleanup(func() { _, _ = d.DeleteTaskCategory(blue.ID) })

	hasCategory := func(team string, id int64) bool {
		categories, err := d.ListTaskCategories(team)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range categories {
			if c.ID == id {
				return true
			}
		}
		return false
	}
	if !hasCategory("red", red.ID) || hasCategory("red", blue.ID) {
		t.Fatal("red category list must hold only red categories")
	}
	if !hasCategory("blue", blue.ID) || hasCategory("blue", red.ID) {
		t.Fatal("blue category list must hold only blue categories")
	}

	if _, err := d.CreateTaskWithOptions("blue task", "goal", TaskCreateOptions{Team: "blue", CategoryID: &red.ID}); !errors.Is(err, ErrTaskCategoryNotFound) {
		t.Fatalf("blue task with red category: err=%v, want %v", err, ErrTaskCategoryNotFound)
	}
	task, err := d.CreateTaskWithOptions("blue task", "goal", TaskCreateOptions{Team: "blue", CategoryID: &blue.ID})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
	loaded, err := d.GetTask(task.ID)
	if err != nil || loaded == nil || loaded.Team != "blue" {
		t.Fatalf("blue task=%+v err=%v", loaded, err)
	}
	if _, err := d.SetTaskCategory(task.ID, &red.ID); err == nil {
		t.Fatal("moving a blue task into a red category must fail")
	}

	legacy, err := d.CreateTaskWithOptions("legacy task", "goal", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(legacy.ID) })
	if legacy.Team != "red" {
		t.Fatalf("task without a team: team=%q, want red", legacy.Team)
	}
}
