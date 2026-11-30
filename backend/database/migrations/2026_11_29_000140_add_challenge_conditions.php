<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    /**
     * Run the migrations.
     *
     * Twin of backend-go/db/migrations/00140_challenge_conditions.sql (docs/go-migration/migrations.md, D-219):
     * challenges.conditions — the mode / phase / symptom conditions of a «پیشنهاد امروز» suggestion. Used only by the
     * Go backend: schema only, no model change (production Laravel keeps reading cycle_day_from / cycle_day_to).
     */
    public function up(): void
    {
        if (! Schema::hasColumn('challenges', 'conditions')) {
            Schema::table('challenges', function (Blueprint $table) {
                $table->json('conditions')->nullable();
            });
        }
    }

    /**
     * Reverse the migrations.
     */
    public function down(): void
    {
        if (Schema::hasColumn('challenges', 'conditions')) {
            Schema::table('challenges', function (Blueprint $table) {
                $table->dropColumn('conditions');
            });
        }
    }
};
