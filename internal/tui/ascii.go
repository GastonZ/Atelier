// Dragon ASCII art for atelier Mission Control welcome screen.
// Source: design/isekai-theme/direction-original-portal.txt (approved by the
// user, S3/T5 L17): the user's original dragon, unchanged, inside an elliptical
// rune portal ring. 46 lines x 100 cols, 7-bit ASCII, LF endings.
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

// DragonArt is the welcome-screen art: the original dragon (originalDragonArt)
// padded with 2 blank rows above and below, with an elliptical rune portal
// ring and sparkles drawn only in the cells the dragon leaves blank.
// Canvas: 46 lines x 100 columns. 7-bit ASCII only (no backticks). Trailing
// spaces are significant: every line is padded to the same width.
// Contents copied byte-exact (LF endings) from
// design/isekai-theme/direction-original-portal.txt.
const DragonArt = `                                       -----------ooooooo----                                       
                                --------                    --------                                
                           ::::::       .    .   .    .    .       ::::::                           
                        ::::        .                          .     :+ ::::                        
                     ::::      .                                    #-     ::::                     
                  +++      .                                      %%    .     -*::                  
                ++     .                                       =@%         :#%    ::                
             :::    .                                       -%@#: =      +@%:  .    +++             
            ::                                           -%@@++%#     +@@%:           ++            
          ::    .                                    :#@@@@@@#    :*@@%-           .    +:          
         ::  .                                   =#@@@%+-     -#@@@#: :-=             .  ::         
       ::                                    -#@@@%=     =#@@@@@@@%@#=                     ::       
      ::   .                               #=      -#@@@@@@@@@@*:                       .   ::      
     ::                                   :-+%@@@@@@%%#+-                                    ::     
    ::   .                            +@@@@@@#+-       -+ %@@@@%*=:                       .   ::    
    :                              +@@@@%- :=*###%%%@@@# :@@@@@@@@@@@#=-                       :    
   :   .                         *@@@% #@@@@@@@@@@@@@@:                                     .   :   
  |:                           :@@@@%@@@@@@@@@@@@@%=  --  :#@@@*-                               :|  
  |   .                       +@@@@@@@@@@@%#*+-:   +@@@@@%-  +@@@@@+                         .   |  
 ||                          *@@@@@#- :=+=:     :=%@@@@@@@@@=  =@@@@@#                           || 
 o   .                      +@@@#:#@@@@@@@@@@%+ +#:  :#@@@@@@@:  #@@@@@#                      .   | 
 o                         :@@# =@@@@@@*       - =@@%-  -%@@@@@#  -@@@@@@-                        | 
 o                        :@@=  @@@@@=   -@@@@*   +@@@@+  :%@@@@%   @@@@@@#                   .   o 
 |   .                   :@@- :@@@@@-   #@@@@@@@:  @- @@@=  -@@@@@   @@-%@@@                      o 
 |                      *@@%%@@@@@@#   +@@@@@@@@=  *   =@@%   %@@@@  -@@%  :##                    o 
 |   .               -#@@@@@@@@@@@@+   *@@@@@@@@-       :@@@:  #@@@@  +@@@:                   .   o 
 ||              @@@@@@@@@@@@@@+:       #@@@@@@%          @@@   %@@@=  @@@%                      || 
  |   .         -@@@-%@@@@@@@@%          :@@@@#           =@@%  :@@@@  =@@@*                 .   |  
  |:            -@@@@@@@@@@# +%@#:   :=%@@@@#              %@@*  +@@@- :@@@@:                   :|  
   :   .        :@@@@@@@## :     =%@@@@@%+:                #@@@  :@@@+  @@@@#               .   :   
    :            %@%=@+:-        *@@*:                     *@#@-  @@@*  @@@@%                  :    
    ::   .                    :@%:                         ** @+  %@@*  @@+#@#            .   ::    
     ::                     :#+                            +- @#  @@@+ :@@@  --              ::     
      ::   .               :=                              :  @*  @@@= +@@@:            .   ::      
       ::                                                    :@- -@@@  @@@@                ::       
         ::  .                                               #@: *@@+ +@@@#           .  ::         
          :+    .                                           -@+ -@@@ -@@@@-        .    ::          
            ++                                              %%  %@@  @@=@%            ::            
             +++    .                                      #%  #@@  @@# @*     .    :::             
                ::     .                                  ##  %@% -@@@:  +  .     ++                
                  :::      .                             %= :@@+ =@@@-  .      +++                  
                     ::::      .                       =*  *@#   @@@:      ::::                     
                        ::::        .                :-  +@+   .=@+     ::::                        
                           ::::::       .    .    .   :+=  .    *- ::::::                           
                                --------                    --------                                
                                       ----ooooooo-----------                                       `

// originalDragonArt is the user's original 42x100 dragon (design/isekai-theme/
// original-dragon.txt, the welcome art before the portal). It sits at row
// offset dragonRowOffset inside DragonArt; intro.go uses it to tell the
// dragon's cells from the portal's, so the dragon keeps its exact shape and
// its single dragonRed color.
const originalDragonArt = `                                                                       :                            
                                                                     :+                             
                                                                    #-                              
                                                                  %%          -*                    
                                                               =@%         :#%                      
                                                            -%@#: =      +@%:                       
                                                         -%@@++%#     +@@%:                         
                                                     :#@@@@@@#    :*@@%-                            
                                                 =#@@@%+-     -#@@@#: :-=                           
                                             -#@@@%=     =#@@@@@@@%@#=                              
                                           #=      -#@@@@@@@@@@*:                                   
                                          :-+%@@@@@@%%#+-                                           
                                      +@@@@@@#+-       -+ %@@@@%*=:                                 
                                   +@@@@%- :=*###%%%@@@# :@@@@@@@@@@@#=-                            
                                 *@@@% #@@@@@@@@@@@@@@:                                             
                               :@@@@%@@@@@@@@@@@@@%=  --  :#@@@*-                                   
                              +@@@@@@@@@@@%#*+-:   +@@@@@%-  +@@@@@+                                
                             *@@@@@#- :=+=:     :=%@@@@@@@@@=  =@@@@@#                              
                            +@@@#:#@@@@@@@@@@%+ +#:  :#@@@@@@@:  #@@@@@#                            
                           :@@# =@@@@@@*       - =@@%-  -%@@@@@#  -@@@@@@-                          
                          :@@=  @@@@@=   -@@@@*   +@@@@+  :%@@@@%   @@@@@@#                         
                         :@@- :@@@@@-   #@@@@@@@:  @- @@@=  -@@@@@   @@-%@@@                        
                        *@@%%@@@@@@#   +@@@@@@@@=  *   =@@%   %@@@@  -@@%  :##                      
                     -#@@@@@@@@@@@@+   *@@@@@@@@-       :@@@:  #@@@@  +@@@:                         
                 @@@@@@@@@@@@@@+:       #@@@@@@%          @@@   %@@@=  @@@%                         
                -@@@-%@@@@@@@@%          :@@@@#           =@@%  :@@@@  =@@@*                        
                -@@@@@@@@@@# +%@#:   :=%@@@@#              %@@*  +@@@- :@@@@:                       
                :@@@@@@@## :     =%@@@@@%+:                #@@@  :@@@+  @@@@#                       
                 %@%=@+:-        *@@*:                     *@#@-  @@@*  @@@@%                       
                              :@%:                         ** @+  %@@*  @@+#@#                      
                            :#+                            +- @#  @@@+ :@@@  --                     
                           :=                              :  @*  @@@= +@@@:                        
                                                             :@- -@@@  @@@@                         
                                                             #@: *@@+ +@@@#                         
                                                            -@+ -@@@ -@@@@-                         
                                                            %%  %@@  @@=@%                          
                                                           #%  #@@  @@# @*                          
                                                          ##  %@% -@@@:  +                          
                                                         %= :@@+ =@@@-                              
                                                       =*  *@#   @@@:                               
                                                     :-  +@+    =@+                                 
                                                      :+=       *-                                  `

// dragonRowOffset is the number of blank padding rows above the original
// dragon inside DragonArt.
const dragonRowOffset = 2

// DragonRows is the line count of DragonArt, computed at init from the const.
// On shorter terminals the welcome crops the portal ring rows (intro.go
// dragonCrop) down to DragonMinRows, the original dragon's rows.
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
