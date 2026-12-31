package ai

import (
	"math/rand"
	"sort"

	"github.com/dufferx/damas-ssh/internal/game"
)

// Difficulty controls search depth, tactical accuracy, and huffing awareness.
type Difficulty int

const (
	DifficultyEasy Difficulty = iota
	DifficultyMedium
	DifficultyHard
)

// String returns the Spanish display label for d.
func (d Difficulty) String() string {
	switch d {
	case DifficultyEasy:
		return "Fácil"
	case DifficultyHard:
		return "Difícil"
	default:
		return "Medio"
	}
}

// Next cycles Easy -> Medium -> Hard -> Easy.
func (d Difficulty) Next() Difficulty {
	return (d + 1) % 3
}

// Prev cycles Easy -> Hard -> Medium -> Easy.
func (d Difficulty) Prev() Difficulty {
	return (d + 2) % 3
}

// Step represents one move or jump step for the CPU.
type Step struct {
	From game.Coord
	To   game.Coord
}

type turnPlan struct {
	steps     []Step
	isCapture bool
}

const (
	winScore  = 100000
	infScore  = 1000000
	maxSearch = 6
)

// ChooseHuff decides whether the CPU notices and huffs an opponent's offending piece.
// Must be called with the authoritative server board (which retains Huffable).
func ChooseHuff(b *game.Board, cpuRole game.PlayerID, diff Difficulty, rng *rand.Rand) (game.Coord, bool) {
	if b.IsOver() || b.Turn != cpuRole || b.ChainPiece != nil || len(b.Huffable) == 0 {
		return game.Coord{}, false
	}

	chance := 1.0
	switch diff {
	case DifficultyEasy:
		chance = 0.35
	case DifficultyMedium:
		chance = 0.75
	case DifficultyHard:
		chance = 1.0
	}

	if chance < 1.0 && rng != nil && rng.Float64() > chance {
		return game.Coord{}, false
	}

	// Collect all valid huffable enemy pieces; prioritize huffing Kings first.
	opp := cpuRole.Opponent()
	var best game.Coord
	found := false
	bestIsKing := false
	for c := range b.Huffable {
		p := b.Cells[c.Row][c.Col]
		if p.Owner != opp {
			continue
		}
		if !found || (p.IsKing && !bestIsKing) {
			best = c
			bestIsKing = p.IsKing
			found = true
		}
	}
	return best, found
}

// ChooseMove selects the next single step (or next jump in an active chain) for cpuRole.
func ChooseMove(b *game.Board, cpuRole game.PlayerID, diff Difficulty, rng *rand.Rand) (Step, bool) {
	if b.IsOver() || b.Turn != cpuRole {
		return Step{}, false
	}

	// Generate complete turn plans (each plan is either a full capture chain or a quiet move).
	plans := generateTurnPlans(b, cpuRole, true)
	if len(plans) == 0 {
		return Step{}, false
	}

	// Split capture plans vs quiet plans.
	var capturePlans, quietPlans []turnPlan
	for _, pl := range plans {
		if pl.isCapture {
			capturePlans = append(capturePlans, pl)
		} else {
			quietPlans = append(quietPlans, pl)
		}
	}

	// In Medium and Hard, the CPU never voluntarily skips a capture (would risk getting huffed).
	// In Easy, the CPU occasionally overlooks a capture (~25%) so the human can huff it!
	candidates := plans
	if len(capturePlans) > 0 {
		if diff != DifficultyEasy || len(quietPlans) == 0 || (rng != nil && rng.Float64() >= 0.25) {
			candidates = capturePlans
		} else {
			candidates = quietPlans
		}
	}

	if len(candidates) == 1 {
		return candidates[0].steps[0], true
	}

	depth := 3
	noise := 12
	switch diff {
	case DifficultyEasy:
		depth = 1
		noise = 65
	case DifficultyMedium:
		depth = 3
		noise = 14
	case DifficultyHard:
		depth = 5
		noise = 0
	}

	// Order candidates: longer captures first for faster alpha-beta cutoffs.
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].isCapture != candidates[j].isCapture {
			return candidates[i].isCapture
		}
		return len(candidates[i].steps) > len(candidates[j].steps)
	})

	bestScore := -infScore
	var bestPlan turnPlan
	alpha := -infScore
	beta := infScore

	for _, pl := range candidates {
		next := applyPlan(b, cpuRole, pl)
		score := alphaBeta(next, depth-1, alpha, beta, false, cpuRole)
		if noise > 0 && rng != nil {
			score += rng.Intn(2*noise+1) - noise
		}
		if score > bestScore {
			bestScore = score
			bestPlan = pl
		}
		if score > alpha {
			alpha = score
		}
	}

	return bestPlan.steps[0], true
}

func alphaBeta(b *game.Board, depth, alpha, beta int, maximizing bool, cpuRole game.PlayerID) int {
	if b.Winner == cpuRole {
		return winScore + depth
	}
	if b.Winner == cpuRole.Opponent() {
		return -winScore - depth
	}
	if b.IsDraw {
		return 0
	}
	if depth <= 0 {
		return evaluate(b, cpuRole)
	}

	side := b.Turn
	// Inside search, assume rational play (take captures when available to avoid being huffed).
	plans := generateTurnPlans(b, side, false)
	if len(plans) == 0 {
		if side == cpuRole {
			return -winScore - depth
		}
		return winScore + depth
	}

	if maximizing {
		val := -infScore
		for _, pl := range plans {
			next := applyPlan(b, side, pl)
			score := alphaBeta(next, depth-1, alpha, beta, next.Turn == cpuRole, cpuRole)
			if score > val {
				val = score
			}
			if val > alpha {
				alpha = val
			}
			if alpha >= beta {
				break
			}
		}
		return val
	}

	val := infScore
	for _, pl := range plans {
		next := applyPlan(b, side, pl)
		score := alphaBeta(next, depth-1, alpha, beta, next.Turn == cpuRole, cpuRole)
		if score < val {
			val = score
		}
		if val < beta {
			beta = val
		}
		if alpha >= beta {
			break
		}
	}
	return val
}

// generateTurnPlans enumerates complete single-turn plans for 'side'.
// If includeQuietWithCaptures is false and captures exist, only capture plans are returned.
func generateTurnPlans(b *game.Board, side game.PlayerID, includeQuietWithCaptures bool) []turnPlan {
	all := b.AllLegalMoves(side)
	if len(all) == 0 {
		return nil
	}

	var captures []turnPlan
	var quiets []turnPlan

	for from, opts := range all {
		for _, opt := range opts {
			step := Step{From: from, To: opt.To}
			if opt.Captured != nil {
				expandCapturePlan(b, side, []Step{step}, &captures)
			} else {
				quiets = append(quiets, turnPlan{
					steps:     []Step{step},
					isCapture: false,
				})
			}
		}
	}

	if len(captures) > 0 && !includeQuietWithCaptures {
		return captures
	}
	return append(captures, quiets...)
}

func expandCapturePlan(b *game.Board, side game.PlayerID, prefix []Step, out *[]turnPlan) {
	next := b.Clone()
	last := prefix[len(prefix)-1]
	mv, err := next.MakeMove(side, last.From, last.To)
	if err != nil {
		return
	}
	if !mv.ChainGoing || next.ChainPiece == nil || next.IsOver() {
		cp := make([]Step, len(prefix))
		copy(cp, prefix)
		*out = append(*out, turnPlan{steps: cp, isCapture: true})
		return
	}

	cpCoord := *next.ChainPiece
	further := next.ValidMoves(cpCoord)
	if len(further) == 0 {
		cp := make([]Step, len(prefix))
		copy(cp, prefix)
		*out = append(*out, turnPlan{steps: cp, isCapture: true})
		return
	}
	for dst := range further {
		nextPrefix := make([]Step, len(prefix)+1)
		copy(nextPrefix, prefix)
		nextPrefix[len(prefix)] = Step{From: cpCoord, To: dst}
		expandCapturePlan(next, side, nextPrefix, out)
	}
}

func applyPlan(b *game.Board, side game.PlayerID, pl turnPlan) *game.Board {
	next := b.Clone()
	for _, st := range pl.steps {
		if _, err := next.MakeMove(side, st.From, st.To); err != nil {
			break
		}
	}
	return next
}

func evaluate(b *game.Board, perspective game.PlayerID) int {
	kingVal := 260
	if b.Variant == game.VariantSpanish {
		kingVal = 350
	}

	opp := perspective.Opponent()
	score := 0

	for r := 0; r < game.BoardSize; r++ {
		for c := 0; c < game.BoardSize; c++ {
			p := b.Cells[r][c]
			if p.Owner == game.Empty {
				continue
			}

			val := 100
			if p.IsKing {
				val = kingVal
				// Kings control center strongly.
				if r >= 2 && r <= 5 && c >= 2 && c <= 5 {
					val += 18
				}
			} else {
				// Pawn advancement toward promotion row.
				adv := r
				backRank := 0
				if p.Owner == game.Player1 {
					adv = game.BoardSize - 1 - r
					backRank = game.BoardSize - 1
				}
				val += adv * 7

				// Center control bonus.
				if r >= 2 && r <= 5 && c >= 2 && c <= 5 {
					val += 12
				}
				// Back-rank protection helps block opponent promotion.
				if r == backRank {
					val += 14
				}
				// Side-edge safety (cannot be jumped on columns A or H).
				if c == 0 || c == game.BoardSize-1 {
					val += 6
				}
			}

			if p.Owner == perspective {
				score += val
			} else if p.Owner == opp {
				score -= val
			}
		}
	}

	return score
}
