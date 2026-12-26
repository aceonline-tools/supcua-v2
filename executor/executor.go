package executor

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime/debug"
	"time"

	"github.com/yanmad27/supcua-v2/model"
)

// InputSimulatorInterface abstracts input simulation for testing.
type InputSimulatorInterface interface {
	MoveMouse(positionX, positionY int) error
	GetCursorPos() (int, int)
	MouseLeftDown()
	MouseLeftUp()
	MouseRightDown()
	MouseRightUp()
	KeyDown(keyName string) error
	KeyUp(keyName string) error
	LockMouse()
	UnlockMouse()
	LockKeyboard()
	UnlockKeyboard()
	UnlockAll()
}

// ImageDetectorInterface abstracts image detection for testing.
type ImageDetectorInterface interface {
	FindImage(imageBase64 string, searchRegion *model.Region) (foundX int, foundY int, found bool, err error)
}

// StatusCallback is called when the executor status changes.
type StatusCallback func(scriptID string, status string, errorMessage string)

// Executor runs script actions line by line.
type Executor struct {
	inputSimulator     InputSimulatorInterface
	imageDetector      ImageDetectorInterface
	keyPressDurationMs int
	foundPositionX     int
	foundPositionY     int
	storedPositionX    int
	storedPositionY    int
	progress           *Progress
	ifWeights          map[*model.Action]int64
	resolveScript      ScriptResolver
	chain              []chainEntry
	planning           map[string]bool
	weights            map[string]weightMemo
	modDriver          ModifierDriver
}

// Run error codes carried by RunError so the UI can localise the failure.
const (
	ErrCodeMissingScript = "missing_script"
	ErrCodeScriptCycle   = "script_cycle"
	ErrCodeScriptDepth   = "script_depth"
)

// RunError is a run failure the user should see; Detail is the script ID (missing) or the chain (cycle, depth).
type RunError struct{ Code, Detail, Message string }

func (e *RunError) Error() string { return e.Message }

// ScriptResolver looks up a script by its stable ID in the snapshot a run started with.
type ScriptResolver func(id string) (model.Script, bool)

type chainEntry struct{ id, name string }

// NewExecutor creates an Executor with the given input simulator, image detector, and key press duration.
func NewExecutor(inputSimulator InputSimulatorInterface, imageDetector ImageDetectorInterface, keyPressDurationMs int) *Executor {
	return &Executor{
		inputSimulator:     inputSimulator,
		imageDetector:      imageDetector,
		keyPressDurationMs: keyPressDurationMs,
		modDriver:          platformModifierDriver(),
	}
}

// SetModifierDriver replaces the platform driver ExecuteNeutralized uses (tests; nil disables it).
func (scriptExecutor *Executor) SetModifierDriver(d ModifierDriver) { scriptExecutor.modDriver = d }

// ExecuteNeutralized is ExecuteWith for a run started by a modifier+key hotkey: with a non-empty
// mask, the script's key-downs and mouse-button-downs are delivered without the trigger modifiers
// the user still holds (see neutraliser). An empty mask, or no platform driver, is plain ExecuteWith, except that
// a modifier the script leaves down is released when the run ends.
func (scriptExecutor *Executor) ExecuteNeutralized(ctx context.Context, script model.Script, resolve ScriptResolver, mask ModMask) error {
	inner := scriptExecutor.inputSimulator
	if mask != 0 && scriptExecutor.modDriver != nil {
		n := newNeutraliser(inner, mask, scriptExecutor.modDriver)
		scriptExecutor.inputSimulator = n
		defer func() { scriptExecutor.inputSimulator = inner; n.finish() }()
	} else {
		r := &modReleaser{InputSimulatorInterface: inner, held: map[uint16]string{}}
		scriptExecutor.inputSimulator = r
		defer func() { scriptExecutor.inputSimulator = inner; r.finish() }()
	}
	return scriptExecutor.ExecuteWith(ctx, script, resolve)
}

// Execute runs a script's actions. Blocks until complete, cancelled, or error.
// run_script actions cannot resolve their target and fail the run.
func (scriptExecutor *Executor) Execute(ctx context.Context, script model.Script) error {
	return scriptExecutor.ExecuteWith(ctx, script, nil)
}

// ExecuteWith is Execute with a resolver for run_script actions. A run_script action runs its
// target's actions once, in place, under the same ctx and run state; the target's RunMode, hotkeys
// and Enabled flag do not apply to the nested run.
func (scriptExecutor *Executor) ExecuteWith(ctx context.Context, script model.Script, resolve ScriptResolver) (err error) {
	defer scriptExecutor.inputSimulator.UnlockAll()
	scriptExecutor.resolveScript = resolve
	scriptExecutor.chain = scriptExecutor.chain[:0]
	scriptExecutor.weights, scriptExecutor.planning = nil, nil
	if script.ID != "" {
		scriptExecutor.chain = append(scriptExecutor.chain, chainEntry{script.ID, script.Name})
	}
	defer func() {
		scriptExecutor.resolveScript, scriptExecutor.chain, scriptExecutor.weights, scriptExecutor.planning = nil, nil, nil, nil
	}()
	if scriptExecutor.progress != nil {
		scriptExecutor.ifWeights = map[*model.Action]int64{}
		total, indeterminate := scriptExecutor.planWeight(script.Actions)
		scriptExecutor.progress.begin(total, indeterminate)
		defer func() { scriptExecutor.progress.end(err == nil) }()
	}
	for {
		if err := scriptExecutor.executeActions(ctx, script.Actions); err != nil {
			return err
		}
		if script.RunMode != model.RunModeInfinite {
			return nil
		}
		if p := scriptExecutor.progress; p != nil {
			p.restart(p.total.Load())
		}
		if err := nextIteration(ctx, len(script.Actions) == 0); err != nil {
			return err
		}
	}
}

// nextIteration checks cancellation between iterations of an infinite loop and,
// when the body is empty, yields briefly so the loop does not spin a CPU core.
func nextIteration(ctx context.Context, emptyBody bool) error {
	if !emptyBody {
		return ctx.Err()
	}
	t := time.NewTimer(emptyLoopYield)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

const emptyLoopYield = time.Millisecond

// waitPollInterval is the delay between image checks in wait_for_image.
var waitPollInterval = 200 * time.Millisecond

func (scriptExecutor *Executor) executeActions(ctx context.Context, actionList []model.Action) error {
	i := 0
	for i < len(actionList) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		currentAction := actionList[i]

		if currentAction.Type == "loop_end" {
			i++
			continue
		}

		if currentAction.Type == model.ActionLoop {
			// If nested actions are stored inside the loop action, use those
			if len(currentAction.Actions) > 0 {
				if err := scriptExecutor.executeLoop(ctx, currentAction); err != nil {
					return err
				}
				i++
				continue
			}
			// Otherwise find matching loop_end in the flat list
			loopStart := i
			depth := 1
			j := i + 1
			for j < len(actionList) && depth > 0 {
				if actionList[j].Type == model.ActionLoop {
					depth++
				} else if actionList[j].Type == "loop_end" {
					depth--
				}
				j++
			}
			bodyEnd := j - 1
			if depth > 0 {
				bodyEnd = j
			}
			loopBody := actionList[loopStart+1 : bodyEnd]
			count := currentAction.LoopCount
			if count == 0 {
				for {
					if err := scriptExecutor.executeActions(ctx, loopBody); err != nil {
						return err
					}
					if err := nextIteration(ctx, len(loopBody) == 0); err != nil {
						return err
					}
				}
			} else {
				for k := 0; k < count; k++ {
					if err := scriptExecutor.executeActions(ctx, loopBody); err != nil {
						return err
					}
				}
			}
			i = j
			continue
		}

		if err := scriptExecutor.runLeaf(ctx, currentAction, &actionList[i]); err != nil {
			log.Printf("action error: %v", err)
			return err
		}
		i++
	}
	return nil
}

func (scriptExecutor *Executor) executeOneAction(ctx context.Context, currentAction model.Action) error {
	switch currentAction.Type {
	case model.ActionMouseMove:
		return scriptExecutor.executeMouseMove(currentAction)

	case model.ActionMouseStorePos:
		x, y := scriptExecutor.inputSimulator.GetCursorPos()
		scriptExecutor.storedPositionX = x
		scriptExecutor.storedPositionY = y
		return nil

	case model.ActionMouseMoveStored:
		return scriptExecutor.inputSimulator.MoveMouse(scriptExecutor.storedPositionX, scriptExecutor.storedPositionY)

	case model.ActionMouseLeftClick:
		scriptExecutor.inputSimulator.MouseLeftDown()
		scriptExecutor.inputSimulator.MouseLeftUp()
		return nil

	case model.ActionMouseRightClick:
		scriptExecutor.inputSimulator.MouseRightDown()
		scriptExecutor.inputSimulator.MouseRightUp()
		return nil

	case model.ActionMouseLeftDouble:
		scriptExecutor.inputSimulator.MouseLeftDown()
		scriptExecutor.inputSimulator.MouseLeftUp()
		scriptExecutor.inputSimulator.MouseLeftDown()
		scriptExecutor.inputSimulator.MouseLeftUp()
		return nil

	case model.ActionMouseRightDouble:
		scriptExecutor.inputSimulator.MouseRightDown()
		scriptExecutor.inputSimulator.MouseRightUp()
		scriptExecutor.inputSimulator.MouseRightDown()
		scriptExecutor.inputSimulator.MouseRightUp()
		return nil

	case model.ActionMouseLeftDown:
		scriptExecutor.inputSimulator.MouseLeftDown()
		return nil

	case model.ActionMouseLeftUp:
		scriptExecutor.inputSimulator.MouseLeftUp()
		return nil

	case model.ActionMouseRightDown:
		scriptExecutor.inputSimulator.MouseRightDown()
		return nil

	case model.ActionMouseRightUp:
		scriptExecutor.inputSimulator.MouseRightUp()
		return nil

	case model.ActionKeyPress:
		return scriptExecutor.executeKeyPress(ctx, currentAction)

	case model.ActionKeyDown:
		return scriptExecutor.inputSimulator.KeyDown(currentAction.Key)

	case model.ActionKeyUp:
		return scriptExecutor.inputSimulator.KeyUp(currentAction.Key)

	case model.ActionDelay:
		return scriptExecutor.executeDelay(ctx, currentAction)

	case model.ActionLoop:
		return scriptExecutor.executeLoop(ctx, currentAction)

	case model.ActionWaitForImage:
		return scriptExecutor.executeWaitForImage(ctx, currentAction)

	case model.ActionIfImage:
		return scriptExecutor.executeIfImage(ctx, currentAction)

	case model.ActionRunScript:
		return scriptExecutor.executeRunScript(ctx, currentAction)

	case model.ActionLockMouse:
		scriptExecutor.inputSimulator.LockMouse()
		return nil

	case model.ActionUnlockMouse:
		scriptExecutor.inputSimulator.UnlockMouse()
		return nil

	case model.ActionLockKeyboard:
		scriptExecutor.inputSimulator.LockKeyboard()
		return nil

	case model.ActionUnlockKeyboard:
		scriptExecutor.inputSimulator.UnlockKeyboard()
		return nil

	default:
		return fmt.Errorf("unknown action type: %s", currentAction.Type)
	}
}

// executeRunScript runs the referenced script's actions once in place. The active script chain
// rejects cycles and nesting beyond model.MaxScriptDepth; a missing target fails the run because
// silently skipping a step of a macro chain is more dangerous than stopping.
func (scriptExecutor *Executor) executeRunScript(ctx context.Context, currentAction model.Action) error {
	id := currentAction.ScriptID
	var target model.Script
	found := false
	if scriptExecutor.resolveScript != nil {
		target, found = scriptExecutor.resolveScript(id)
	}
	if !found {
		return &RunError{ErrCodeMissingScript, id, fmt.Sprintf("referenced script %q not found", id)}
	}
	for _, entry := range scriptExecutor.chain {
		if entry.id == id {
			chain := model.FormatChain(append(scriptExecutor.chainNames(), target.Name))
			return &RunError{ErrCodeScriptCycle, chain, "script cycle: " + chain}
		}
	}
	if len(scriptExecutor.chain) >= model.MaxScriptDepth {
		chain := model.FormatChain(append(scriptExecutor.chainNames(), target.Name))
		return &RunError{ErrCodeScriptDepth, chain, fmt.Sprintf("script nesting too deep (max %d): %s", model.MaxScriptDepth, chain)}
	}
	scriptExecutor.chain = append(scriptExecutor.chain, chainEntry{id, target.Name})
	defer func() { scriptExecutor.chain = scriptExecutor.chain[:len(scriptExecutor.chain)-1] }()
	return scriptExecutor.executeActions(ctx, target.Actions)
}

func (scriptExecutor *Executor) chainNames() []string {
	names := make([]string, len(scriptExecutor.chain))
	for i, entry := range scriptExecutor.chain {
		names[i] = entry.name
		if names[i] == "" {
			names[i] = entry.id
		}
	}
	return names
}

func (scriptExecutor *Executor) executeMouseMove(currentAction model.Action) error {
	if currentAction.Source == "found" {
		targetX := scriptExecutor.foundPositionX + currentAction.OffsetX
		targetY := scriptExecutor.foundPositionY + currentAction.OffsetY
		return scriptExecutor.inputSimulator.MoveMouse(targetX, targetY)
	}
	return scriptExecutor.inputSimulator.MoveMouse(currentAction.X, currentAction.Y)
}

func (scriptExecutor *Executor) executeDelay(ctx context.Context, currentAction model.Action) error {
	delayTimer := time.NewTimer(time.Duration(currentAction.DelayMs) * time.Millisecond)
	defer delayTimer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-delayTimer.C:
		return nil
	}
}

func (scriptExecutor *Executor) executeLoop(ctx context.Context, currentAction model.Action) error {
	if currentAction.LoopCount == 0 {
		// Infinite loop — runs until context cancelled
		for {
			if err := scriptExecutor.executeActions(ctx, currentAction.Actions); err != nil {
				return err
			}
			if err := nextIteration(ctx, len(currentAction.Actions) == 0); err != nil {
				return err
			}
		}
	}
	for iteration := 0; iteration < currentAction.LoopCount; iteration++ {
		if err := scriptExecutor.executeActions(ctx, currentAction.Actions); err != nil {
			return err
		}
	}
	return nil
}

func (scriptExecutor *Executor) executeWaitForImage(ctx context.Context, currentAction model.Action) error {
	if scriptExecutor.imageDetector == nil {
		return fmt.Errorf("image detector not available")
	}

	timeoutDuration := time.Duration(currentAction.TimeoutMs) * time.Millisecond
	deadlineTimer := time.NewTimer(timeoutDuration)
	defer deadlineTimer.Stop()

	for {
		foundX, foundY, imageFound, err := scriptExecutor.imageDetector.FindImage(currentAction.Image, currentAction.SearchRegion)
		if err != nil {
			return fmt.Errorf("image detection error: %w", err)
		}
		if imageFound {
			if currentAction.UseFoundPosition {
				scriptExecutor.foundPositionX = foundX
				scriptExecutor.foundPositionY = foundY
			}
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadlineTimer.C:
			return fmt.Errorf("wait_for_image timed out after %dms", currentAction.TimeoutMs)
		case <-time.After(waitPollInterval):
			// continue polling
		}
	}
}

func (scriptExecutor *Executor) executeIfImage(ctx context.Context, currentAction model.Action) error {
	if scriptExecutor.imageDetector == nil {
		return fmt.Errorf("image detector not available")
	}

	foundX, foundY, imageFound, err := scriptExecutor.imageDetector.FindImage(currentAction.Image, currentAction.SearchRegion)
	if err != nil {
		return fmt.Errorf("image detection error: %w", err)
	}

	if imageFound {
		if currentAction.UseFoundPosition {
			scriptExecutor.foundPositionX = foundX
			scriptExecutor.foundPositionY = foundY
		}
		return scriptExecutor.executeActions(ctx, currentAction.ThenActions)
	}

	if len(currentAction.ElseActions) > 0 {
		return scriptExecutor.executeActions(ctx, currentAction.ElseActions)
	}
	return nil
}

// sleepCtx waits for d or until ctx is cancelled; tests replace it to observe delays.
var sleepCtx = func(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// executeKeyPress types the action's key sequence in order, pausing KeyDelay
// between keys (not after the last). Cancellation is checked before each key and
// interrupts every wait; whatever is held is released on any exit path.
func (scriptExecutor *Executor) executeKeyPress(ctx context.Context, currentAction model.Action) error {
	sequence, delayMs, err := currentAction.ResolveKeys(false)
	if err != nil {
		return err
	}
	delay := time.Duration(delayMs) * time.Millisecond
	for i, stroke := range sequence {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := scriptExecutor.pressStroke(ctx, stroke); err != nil {
			return err
		}
		if i < len(sequence)-1 && delay > 0 {
			if err := sleepCtx(ctx, delay); err != nil {
				return err
			}
		}
	}
	return nil
}

// pressStroke holds the modifiers and key for keyPressDurationMs, then releases
// everything in reverse. Every release is attempted even if one fails or panics;
// release failures are returned so the action (and script) fails.
func (scriptExecutor *Executor) pressStroke(ctx context.Context, stroke model.KeyStroke) (err error) {
	var held []string
	defer func() {
		if releaseErr := scriptExecutor.releaseAll(held); releaseErr != nil {
			err = errors.Join(err, releaseErr)
		}
	}()
	for _, name := range append(append([]string(nil), stroke.Mods...), stroke.Key) {
		if err := scriptExecutor.inputSimulator.KeyDown(name); err != nil {
			return err
		}
		held = append(held, name)
	}
	return sleepCtx(ctx, time.Duration(scriptExecutor.keyPressDurationMs)*time.Millisecond)
}

func truncateStack(stack []byte) []byte {
	const limit = 2048
	if len(stack) > limit {
		return stack[:limit]
	}
	return stack
}

func (scriptExecutor *Executor) releaseAll(held []string) error {
	var errs []error
	for j := len(held) - 1; j >= 0; j-- {
		name := held[j]
		func() {
			defer func() {
				if r := recover(); r != nil {
					errs = append(errs, fmt.Errorf("release %q panicked: %v\n%s", name, r, truncateStack(debug.Stack())))
				}
			}()
			if err := scriptExecutor.inputSimulator.KeyUp(name); err != nil {
				errs = append(errs, fmt.Errorf("release %q: %w", name, err))
			}
		}()
	}
	return errors.Join(errs...)
}
