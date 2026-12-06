package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/d3l4var/Newsavar/internal/content/application"
	contentdomain "github.com/d3l4var/Newsavar/internal/content/domain"
	mediadomain "github.com/d3l4var/Newsavar/internal/media/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ DB *pgxpool.Pool }

func (r Repository) Resolve(ctx context.Context, contentID int64) (title, body, imageURL, imagePath, chatID, botToken string, err error) {
	err = r.DB.QueryRow(ctx, `SELECT co.title,co.body,co.source_image_url,COALESCE(si.local_path,''),tc.external_chat_id,COALESCE(tc.bot_token,'') FROM content_outputs co JOIN telegram_publish_jobs j ON j.content_output_id=co.id JOIN telegram_channels tc ON tc.id=j.channel_id LEFT JOIN source_images si ON si.article_id=co.article_id AND si.validated_at IS NOT NULL WHERE co.id=$1 AND co.validation_status='approved' AND length(trim(co.source_image_url))>0 AND tc.enabled=true LIMIT 1`, contentID).Scan(&title, &body, &imageURL, &imagePath, &chatID, &botToken)
	if err != nil {
		return "", "", "", "", "", "", fmt.Errorf("resolve content %d: %w", contentID, err)
	}
	return
}

// ResolveAttribution returns the human-readable source name and the editorial
// subcategory label for a content output. Both are rendered in the Telegram
// caption footer and on the public article page.
func (r Repository) ResolveAttribution(ctx context.Context, contentID int64) (sourceName, categoryLabel string, err error) {
	err = r.DB.QueryRow(ctx, `
		SELECT COALESCE(src.name,''), COALESCE(c.label,'')
		FROM content_outputs co
		JOIN articles a ON a.id=co.article_id
		JOIN sources src ON src.id=a.source_id
		LEFT JOIN categories c ON c.slug=src.category
		WHERE co.id=$1`, contentID).Scan(&sourceName, &categoryLabel)
	if err != nil {
		return "", "", fmt.Errorf("resolve attribution %d: %w", contentID, err)
	}
	return sourceName, categoryLabel, nil
}

func (r Repository) CreateOutput(ctx context.Context, articleID, profileID int64, title, body, politicalView, militaryView, economicView string) (int64, error) {
	var image mediadomain.SourceImage
	if err := r.DB.QueryRow(ctx, `SELECT a.source_image_url FROM articles a JOIN source_images si ON si.article_id=a.id AND si.validated_at IS NOT NULL WHERE a.id=$1 AND length(trim(a.source_image_url))>0`, articleID).Scan(&image.URL); err != nil {
		return 0, err
	}
	image.Valid = true
	if err := (contentdomain.Output{Title: title, Body: body, Image: image}).ValidateForPublish(0); err != nil {
		return 0, err
	}
	var v int
	if err := r.DB.QueryRow(ctx, `SELECT COALESCE(MAX(version),0)+1 FROM content_outputs WHERE article_id=$1 AND profile_id=$2`, articleID, profileID).Scan(&v); err != nil {
		return 0, err
	}
	var id int64
	err := r.DB.QueryRow(ctx, `INSERT INTO content_outputs(article_id,profile_id,version,title,body,view_political,view_military,view_economic,source_image_url,source_image_caption,source_image_credit,validation_status)
		SELECT a.id,$2,$3,$4,$5,$6,$7,$8,a.source_image_url,si.caption,si.credit_source,'pending'
		FROM articles a LEFT JOIN source_images si ON si.article_id=a.id
		WHERE a.id=$1 AND length(trim(a.source_image_url))>0
		RETURNING id`, articleID, profileID, v, title, body, politicalView, militaryView, economicView).Scan(&id)
	return id, err
}

// SetGenerationMetadata records which model served an output and how long the
// call took, so provider latency is queryable instead of journal-only.
func (r Repository) SetGenerationMetadata(ctx context.Context, outputID int64, started, finished time.Time, provider, model string) error {
	_, err := r.DB.Exec(ctx, `UPDATE content_outputs
		SET generation_started_at=$2, generation_finished_at=$3,
		    model_provider=NULLIF($4,''), model_name=NULLIF($5,'')
		WHERE id=$1`, outputID, started, finished, provider, model)
	return err
}

func (r Repository) GetForGeneration(ctx context.Context, articleID int64) (application.Article, error) {
	var a application.Article
	err := r.DB.QueryRow(ctx, `SELECT id,title,body,source_image_url FROM articles WHERE id=$1`, articleID).Scan(&a.ID, &a.Title, &a.Body, &a.ImageURL)
	if err != nil {
		return a, err
	}
	return a, nil
}

func (r Repository) GetProfile(ctx context.Context, profileID int64) (contentdomain.Profile, error) {
	var p contentdomain.Profile
	var tone, length, lang, emoji string
	err := r.DB.QueryRow(ctx, `SELECT cp.name,cp.system_prompt,cp.user_prompt,cp.max_tokens,COALESCE(cs.config->>'tone',''),COALESCE(cs.config->>'length',''),COALESCE(cs.config->>'language',''),COALESCE(cs.config->>'emoji_policy','') FROM content_profiles cp LEFT JOIN content_styles cs ON cs.id=CAST(NULLIF(cp.style->>'style_id','') AS bigint) WHERE cp.id=$1 AND cp.enabled=true`, profileID).Scan(&p.Name, &p.SystemPrompt, &p.UserPrompt, &p.MaxTokens, &tone, &length, &lang, &emoji)
	if err != nil {
		return p, err
	}
	p.Style = contentdomain.Style{Name: p.Name, Tone: tone, Length: length, Language: lang, EmojiPolicy: emoji}
	return p, nil
}
