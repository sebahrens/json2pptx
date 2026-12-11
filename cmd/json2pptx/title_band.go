package main

import ()

// The distance from the bottom of a measured (top-anchored) title's text to
// the top of the body zone is the template grid's title_gap_pt, default
// types.DefaultGridTitleGapPt = 18pt (go-slide-creator-wntyw, -5ms8c). It
// absorbs small measurement differences between the estimator and the
// renderer, and it is the one fixed start line the eye finds on every slide;
// the standard gridChromeGapPt is part of it.
