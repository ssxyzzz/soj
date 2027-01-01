package repo

import (
	"context"
	"errors"
	"regexp"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"soj/internal/courseware"
)

// 磁盘中的 difficulty 是课程起点。未单设终点的课程以起点为终点，读时无须改写课程或版本号。
type CourseDifficulty struct {
	MinDifficulty int `bson:"difficulty" json:"difficulty_min"`
	MaxDifficulty int `bson:"maxDifficulty" json:"difficulty_max"`
}

func (d *CourseDifficulty) fillUpperBound() {
	if d.MaxDifficulty == 0 {
		d.MaxDifficulty = d.MinDifficulty
	}
}

type Course struct {
	ID               int64  `bson:"_id" json:"id"`
	Revision         int64  `bson:"revision" json:"revision"`
	Title            string `bson:"title" json:"title"`
	Intro            string `bson:"intro" json:"intro"`
	CourseDifficulty `bson:",inline"`
	Published        bool            `bson:"published" json:"published"`
	Chapters         []CourseChapter `bson:"chapters" json:"chapters"`
	Count            int             `bson:"count" json:"count"`
}

type CourseChapter struct {
	Difficulty int            `bson:"difficulty,omitempty" json:"difficulty"` // 0 跟随课程，1–10 单独指定。
	Title      string         `bson:"title" json:"title"`
	Lessons    []CourseLesson `bson:"lessons" json:"lessons"`
}

type CourseLesson struct {
	ID        string                `bson:"id" json:"id"`
	Pack      string                `bson:"pack" json:"-"`
	Title     string                `bson:"title" json:"title"`
	Tags      []int64               `bson:"tags" json:"tags"`
	Problems  []int64               `bson:"problems" json:"problems"`
	Pages     int                   `bson:"pages" json:"pages"`
	Narration *courseware.Narration `bson:"narration,omitempty" json:"narration,omitempty"`
}

// The stable lesson ID is public. A replacement gets a new internal pack ID,
// so readers holding an old outline cannot fetch a later draft.
type LessonPack struct {
	ID         string            `bson:"_id"`
	Name       string            `bson:"name"`
	Source     []byte            `bson:"source,omitempty"`
	Standalone string            `bson:"standalone,omitempty"`
	Pages      []courseware.Page `bson:"pages"`
}

// CourseCard 只携带列表要显示的字段，直达链接不包含练习、知识点或课件存储标识。
type CourseCard struct {
	ID               int64  `bson:"_id" json:"id"`
	Title            string `bson:"title" json:"title"`
	Intro            string `bson:"intro" json:"intro"`
	CourseDifficulty `bson:",inline"`
	Published        bool `bson:"published" json:"published"`
	Count            int  `bson:"count" json:"count"`
	ChapterCount     int  `bson:"chapterCount" json:"chapter_count"`
	Preview          []struct {
		ID    string `bson:"id" json:"id"`
		Title string `bson:"title" json:"title"`
	} `bson:"preview" json:"preview"`
}

const CoursePageSize = 18

var ErrCourseConflict = errors.New("课程已被其他人修改，请刷新后重试")

func (r *Repo) Courses(ctx context.Context, manage bool, before int64, keyword string) ([]CourseCard, error) {
	filter := bson.M{}
	if !manage {
		filter["published"] = true
	}
	if before > 0 {
		filter["_id"] = bson.M{"$lt": before}
	}
	if keyword != "" {
		filter["title"] = bson.M{"$regex": regexp.QuoteMeta(keyword), "$options": "i"}
	}
	// 只在本页的课程上投影。每章至多取前三节，按原始章节顺序合并，跨过空章。
	firstLessons := bson.M{"$reduce": bson.M{
		"input": "$chapters", "initialValue": bson.A{},
		"in": bson.M{"$slice": bson.A{bson.M{"$concatArrays": bson.A{
			"$$value", bson.M{"$slice": bson.A{"$$this.lessons", 3}},
		}}, 3}},
	}}
	projection := bson.M{
		"title": 1, "intro": 1, "difficulty": 1, "maxDifficulty": 1, "published": 1, "count": 1,
		"chapterCount": bson.M{"$size": "$chapters"},
		"preview":      bson.M{"$map": bson.M{"input": firstLessons, "as": "lesson", "in": bson.M{"id": "$$lesson.id", "title": "$$lesson.title"}}},
	}
	cur, err := r.courses.Find(ctx, filter, options.Find().SetProjection(projection).
		SetSort(bson.D{{Key: "_id", Value: -1}}).SetLimit(CoursePageSize+1))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	rows := []CourseCard{}
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].fillUpperBound()
	}
	return rows, nil
}

func (r *Repo) Course(ctx context.Context, id int64) (*Course, error) {
	var item Course
	err := r.courses.FindOne(ctx, bson.M{"_id": id}).Decode(&item)
	item.fillUpperBound()
	return &item, err
}

func (r *Repo) LessonPack(ctx context.Context, id string, source bool) (*LessonPack, error) {
	var pack LessonPack
	omit := "source"
	if source {
		omit = "pages"
	}
	err := r.lessonPacks.FindOne(ctx, bson.M{"_id": id}, options.FindOne().SetProjection(bson.M{omit: 0})).Decode(&pack)
	if err != nil {
		return nil, err
	}
	if pack.Standalone != "" {
		if source {
			pack.Source = []byte(pack.Standalone)
		} else if len(pack.Pages) == 1 {
			pack.Pages[0].HTML = pack.Standalone
		}
		pack.Standalone = ""
	} else if !source && len(pack.Pages) == 1 && pack.Pages[0].Narration == nil {
		// 无需重传即可播放已入库的有声 HTML。
		pack.Pages[0].Narration = courseware.InspectNarration(pack.Pages[0].HTML)
	}
	return &pack, nil
}

func (c *Course) LessonMap() map[string]CourseLesson {
	m := map[string]CourseLesson{}
	if c != nil {
		for _, ch := range c.Chapters {
			for _, l := range ch.Lessons {
				m[l.ID] = l
			}
		}
	}
	return m
}

// SaveCourse commits the outline, incoming pack and removal of obsolete packs
// together. Passing a nil next deletes the course, nil prev creates a draft.
func (r *Repo) SaveCourse(ctx context.Context, prev, next *Course, pack *LessonPack) error {
	if prev == nil {
		id, err := r.nextSeq(ctx, "course")
		if err != nil {
			return err
		}
		next.ID = id
		next.Revision = 1
		_, err = r.courses.InsertOne(ctx, next)
		return err
	}
	sel := bson.M{"_id": prev.ID, "revision": prev.Revision}
	if next != nil {
		next.ID = prev.ID
		next.Revision = prev.Revision + 1
	}
	var remove []string
	keep := next.LessonMap()
	for id, l := range prev.LessonMap() {
		if keep[id].Pack != l.Pack {
			remove = append(remove, l.Pack)
		}
	}
	saveOutline := func(ctx context.Context) error {
		if next == nil {
			result, err := r.courses.DeleteOne(ctx, sel)
			if err != nil {
				return err
			}
			if result.DeletedCount == 0 {
				return ErrCourseConflict
			}
		} else {
			result, err := r.courses.ReplaceOne(ctx, sel, next)
			if err != nil {
				return err
			}
			if result.MatchedCount == 0 {
				return ErrCourseConflict
			}
		}
		return nil
	}
	if pack == nil && len(remove) == 0 {
		return saveOutline(ctx)
	}
	sess, err := r.cli.StartSession()
	if err != nil {
		return err
	}
	defer sess.EndSession(ctx)
	_, err = sess.WithTransaction(ctx, func(ctx context.Context) (any, error) {
		if err := saveOutline(ctx); err != nil {
			return nil, err
		}
		if pack != nil {
			if _, err := r.lessonPacks.InsertOne(ctx, pack); err != nil {
				return nil, err
			}
		}
		if len(remove) > 0 {
			return r.lessonPacks.DeleteMany(ctx, bson.M{"_id": bson.M{"$in": remove}})
		}
		return nil, nil
	})
	return err
}
