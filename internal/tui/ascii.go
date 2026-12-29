// Dragon ASCII art for atelier Mission Control welcome screen.
// Source: design/isekai-theme/direction-a.txt, "El Portal del Dragon" (approved
// direction A, S3/T5): 29 lines x 92 cols, 7-bit ASCII, LF endings.
//
// This file is BRAND-ONLY. The dragon is identity, not a UI component.
// It appears once on the welcome screen and never in interactive widgets.
// Brand color constants live in styles.go under "// --- Dragon Brand Accents ---".
// The per-cell color mask and the entrance animation frames live in intro.go.
//
// Branding character extends beyond UI palette. Dragon accents are explicitly
// separate from canonical Catppuccin Mocha to prevent contamination of UI styling.
package tui

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

// DragonArt is the welcome-screen art: a double portal ring with a rune band and
// the dragon crossing it towards the viewer (wings in front of the frame, head
// and claws coming out of the vortex).
// Canvas: 29 lines x 92 columns. 7-bit ASCII only (no backticks). Trailing
// spaces are significant: every line is padded to the same width.
// Contents copied byte-exact from design/isekai-theme/direction-a.txt.
const DragonArt = `          .              .                    *                   .             .           
  *            __                                                         __            *   
               \ '-._                                                 _.-' /                
                \    '-._                                         _.-'    /                 
                 \  \    '-._                                 _.-'    /  /                  
                __\  \  \    '-._       /\       /\       _.-'    /  /  /__                 
             __/   \  \  \  \    '-._  /  \     /  \  _.-'    /  /  /  /   \__              
           _/       \  \  \  \  \   '-|   |_ _ _|   |-'   /  /  /  /  /       \_            
         _/    * __/ \/\ /\ /\ /\  \   |   \   /   |   /  /\ /\ /\ /\/ \__ +    \_          
       _/  x   _/       \/  \/  \/  \  \_ (@)_(@) _/  /  \/  \/  \/       \_   x  \_        
      /      _/                      \   \       /   /                      \_      \       
     /  +   /                         \   \ o o /   /                         \   *  \      
    /      /                           \   \___/   /                           \      \     
    /  o  /                             \  v V v  /                             \  o  \     
   |     |                               \ ^ ^ ^ /                               |     |    
.  |  *  |                               /\_ _ _/\                               |  +  |   .
   |     |                              /         \                              |     |    
    \  x  \                        _   /           \   _                        /  x  /     
    \      \                      / \_/             \_/ \                      /      /     
     \  +   \_                   /vVv                 vVv\                   _/   *  /      
      \_      \_                                                           _/      _/       
        \_ o    \__                   ~  ~~~  ~                         __/    o _/         
          \_   *   \___                 ~~ ~~                       ___/   +   _/           
            \__        \_____              ~                  _____/        __/             
               \__  x        \_______________________________/        x  __/                
                  \____   +                                     *   ____/                   
                       \_____   o     *      x      +     o   _____/                        
                             \_______________________________/                              
   .                                                                                     +  `

// DragonRows is the line count of DragonArt, computed at init from the const.
// Used by view.go to decide whether the terminal is large enough for the full welcome.
var DragonRows = strings.Count(DragonArt, "\n") + 1

// DragonCols is the width of the first line of DragonArt, computed at init.
// All lines are uniform width; using the first line is sufficient.
// Used by view.go to decide whether the terminal is wide enough for the full welcome.
var DragonCols = func() int {
	if i := strings.Index(DragonArt, "\n"); i >= 0 {
		return utf8.RuneCountInString(DragonArt[:i])
	}
	return utf8.RuneCountInString(DragonArt)
}()

// RenderDragon applies the given lipgloss style to DragonArt and returns the colored string.
// The caller decides where to place it (typically via lipgloss.Place at center).
// The welcome screen uses RenderDragonFrame for the per-region palette instead.
func RenderDragon(style lipgloss.Style) string {
	return style.Render(DragonArt)
}
