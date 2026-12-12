// internal/simulator/view.go
package simulator

import (
	"time"

	"github.com/abdihaikal/snackbox/internal/domain"
)

type MachineView struct {
	ID            string `json:"id"`
	Online        bool   `json:"online"`
	Version       int    `json:"applied_version"`
	Price         int    `json:"current_price_minor"`
	PromotionID   string `json:"current_promotion_id,omitempty"`
	LocalStock    int    `json:"local_stock"`
	CloudStock    int    `json:"cloud_stock"`
	Pending       int    `json:"pending"`
	Quarantined   int    `json:"quarantined"`
	Recorded      int    `json:"recorded"`
	Applied       int    `json:"applied"`
	LastSeen      int    `json:"last_seen_tick"`
	DuplicateACKs int    `json:"duplicate_acks"`
	LostACKs      int    `json:"lost_acks"`
	OfflineSales  int    `json:"offline_sales"`
	PromoSales    int    `json:"promo_sales"`
}

type View struct {
	FleetSize       int           `json:"fleet_size"`
	TickDuration    string        `json:"tick_duration"`
	Tick            int           `json:"tick"`
	MaxTicks        int           `json:"max_ticks"`
	SimulatedTime   time.Time     `json:"simulated_time"`
	Desired         domain.Config `json:"desired_config"`
	Online          int           `json:"online"`
	Recorded        int           `json:"recorded"`
	Applied         int           `json:"applied"`
	Units           int           `json:"units"`
	Revenue         int64         `json:"revenue_minor"`
	Pending         int           `json:"pending"`
	Quarantined     int           `json:"quarantined"`
	DuplicateACKs   int           `json:"duplicate_acks"`
	LostACKs        int           `json:"lost_acks"`
	OfflineSales    int           `json:"offline_sales"`
	PromoSales      int           `json:"promo_sales"`
	StockInvariant  bool          `json:"stock_invariant"`
	LedgerInvariant bool          `json:"ledger_invariant"`
	Converged       bool          `json:"converged"`
	State           string        `json:"state"`
	Machines        []MachineView `json:"machines"`
}
