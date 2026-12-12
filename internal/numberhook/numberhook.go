// Package numberhook lets package unit make number formats from parsed skeletons.
package numberhook

// Skeleton, which package number sets, has the method
//
//	Skeleton(locale.Tag, numskel.Skeleton) (number.Format, error)
//
// It is number.Skeleton for a parsed skeleton, with the errors that
// number.SkeletonError wraps, such as number.ErrUnit. Its type is any, since
// package number imports this one. A method, unlike a func, is linked only into
// programs that call it.
var Skeleton any
