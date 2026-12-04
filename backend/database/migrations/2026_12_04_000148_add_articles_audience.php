<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    private const INDEX = 'articles_audience_is_published_index';

    /**
     * Run the migrations.
     *
     * Twin of backend-go/db/migrations/00148_articles_audience.sql: who an article is written for (`user` = the women's
     * library, `companion` = the companion's blog) and the partner phases a companion article fits (NULL = any).
     * Rows of the old `category = companion` convention become companion articles. Used only by the Go backend.
     */
    public function up(): void
    {
        if (! Schema::hasColumn('articles', 'audience')) {
            Schema::table('articles', function (Blueprint $table) {
                $table->string('audience', 16)->default('user');
            });
        }
        if (! Schema::hasColumn('articles', 'companion_phases')) {
            Schema::table('articles', function (Blueprint $table) {
                $table->json('companion_phases')->nullable();
            });
        }
        if (! Schema::hasIndex('articles', self::INDEX)) {
            Schema::table('articles', function (Blueprint $table) {
                $table->index(['audience', 'is_published'], self::INDEX);
            });
        }
        DB::table('articles')->where('category', 'companion')->update(['audience' => 'companion']);
    }

    /**
     * Reverse the migrations.
     */
    public function down(): void
    {
        if (Schema::hasIndex('articles', self::INDEX)) {
            Schema::table('articles', function (Blueprint $table) {
                $table->dropIndex(self::INDEX);
            });
        }
        if (Schema::hasColumn('articles', 'companion_phases')) {
            Schema::table('articles', function (Blueprint $table) {
                $table->dropColumn('companion_phases');
            });
        }
        if (Schema::hasColumn('articles', 'audience')) {
            Schema::table('articles', function (Blueprint $table) {
                $table->dropColumn('audience');
            });
        }
    }
};
